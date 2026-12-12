package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Loading state and the status-bar spinner (v1.10.0): one
// loading state covers every asynchronous load the pager waits
// on — a web fetch and conversion, a reload, the startup URL
// load, a session-restore fetch, and a document render in
// flight (Mermaid substitution included, since it runs inside
// the render). While a load runs past a short delay, the status
// bar's left end shows an ASCII spinner and a label naming what
// is loading; fast loads never flash it. Esc during a load
// cancels it where a landing exists (see cancelCurrentLoad).

// spinnerDelay is how long a load must run before the spinner
// appears; spinnerTickInterval is the frame rate.
const (
	spinnerDelay        = 200 * time.Millisecond
	spinnerTickInterval = 100 * time.Millisecond
)

// spinnerFrames is the ASCII frame cycle — safe in fonts
// without braille coverage.
var spinnerFrames = []string{"|", "/", "-", "\\"}

type loadKind int

const (
	loadWeb loadKind = iota
	loadRender
)

// loadState is one load in flight.
type loadState struct {
	id      int
	kind    loadKind
	label   string
	started time.Time
	frame   int
	// cancel aborts the load's work: the fetch and converter
	// contexts for a web load, the renderer subprocesses for a
	// render.
	cancel context.CancelFunc
	// prevDoc and prevRemoteBase snapshot the document a
	// navigation render is replacing, so cancelling the render
	// lands back on it. Nil for a same-document render (resize,
	// reload), which Esc does not cancel.
	prevDoc        *markdown
	prevRemoteBase string
}

// cancellable reports whether Esc cancels this load: a web load
// always (the previous document, or the listing, is the
// landing), a render only when it is replacing a document the
// reader can land back on.
func (l *loadState) cancellable() bool {
	return l.kind == loadWeb || l.prevDoc != nil
}

// loadTracker is the pager's loading state. It is a pointer
// shared by every copy of the pager model, so a load begun from
// the top-level model's Init is the same state the pager's
// update loop ticks and cancels.
type loadTracker struct {
	seq       int
	cur       *loadState
	cancelled map[int]bool
}

// spinnerTickMsg advances the spinner one frame; the id ties it
// to the load that started it, so ticks from a finished or
// superseded load are ignored.
type spinnerTickMsg struct{ id int }

// begin starts tracking a load, superseding any load already in
// flight: the superseded load is cancelled and its eventual
// result ignored, so following a second link while the first
// still loads cannot land the reader on the first. It returns
// the new state and the spinner tick command.
func (t *loadTracker) begin(kind loadKind, label string, cancel context.CancelFunc) (*loadState, tea.Cmd) {
	if t.cur != nil {
		t.markCancelled(t.cur)
	}
	t.seq++
	l := &loadState{
		id:      t.seq,
		kind:    kind,
		label:   label,
		started: time.Now(),
		cancel:  cancel,
	}
	t.cur = l
	id := l.id
	return l, tea.Tick(spinnerTickInterval, func(time.Time) tea.Msg {
		return spinnerTickMsg{id: id}
	})
}

// end clears the tracked load when a terminal message for it
// arrives. A superseded or cancelled load ending does not clear
// its successor.
func (t *loadTracker) end(id int) {
	if t.cur != nil && t.cur.id == id {
		t.cur = nil
	}
}

// markCancelled records a load as cancelled — its result, when
// it arrives, is dropped — and aborts its work.
func (t *loadTracker) markCancelled(l *loadState) {
	if t.cancelled == nil {
		t.cancelled = make(map[int]bool)
	}
	t.cancelled[l.id] = true
	if l.cancel != nil {
		l.cancel()
	}
	if t.cur == l {
		t.cur = nil
	}
}

// isCancelled reports whether a load result should be dropped.
// Id 0 means the message was never tracked and always lands.
func (t *loadTracker) isCancelled(id int) bool {
	return id != 0 && t.cancelled[id]
}

// tick advances the spinner for the load the tick belongs to,
// returning the next tick, or nil when the load is over.
func (t *loadTracker) tick(id int) tea.Cmd {
	if t.cur == nil || t.cur.id != id {
		return nil
	}
	t.cur.frame++
	return tea.Tick(spinnerTickInterval, func(time.Time) tea.Msg {
		return spinnerTickMsg{id: id}
	})
}

// spinnerText is the status bar's loading text — frame, label —
// once the load has run past the appearance delay.
func (t *loadTracker) spinnerText(now time.Time) (string, bool) {
	if t.cur == nil || now.Sub(t.cur.started) < spinnerDelay {
		return "", false
	}
	return spinnerFrames[t.cur.frame%len(spinnerFrames)] + " " + t.cur.label, true
}

// loads returns the pager's load tracker, creating it on first
// use. newPagerModel creates it eagerly; the lazy path covers
// pager models built literally in tests.
func (m *pagerModel) loads() *loadTracker {
	if m.loadState == nil {
		m.loadState = &loadTracker{}
	}
	return m.loadState
}

// beginLoad starts tracking a load in the pager.
func (m *pagerModel) beginLoad(kind loadKind, label string, cancel context.CancelFunc) (*loadState, tea.Cmd) {
	return m.loads().begin(kind, label, cancel)
}

// cancelCurrentLoad implements Esc during a load (v1.10.0): the
// load's contexts are cancelled, its result will be dropped,
// and the reader lands back where they were — the previous
// document for a follow, reload, history restore or navigation
// render; the file listing for a startup URL or session-restore
// load, which has no previous document. A cancelled load adds
// no history stop, and a cancelled history restore keeps its
// stop. The second result is false when no cancellable load is
// in flight, and Esc keeps its ordinary meaning.
func (m *pagerModel) cancelCurrentLoad() (tea.Cmd, bool) {
	t := m.loads()
	l := t.cur
	if l == nil || !l.cancellable() {
		return nil, false
	}
	t.markCancelled(l)
	m.pendingAnchor = ""
	switch {
	case l.kind == loadRender:
		// Land back on the document the render was replacing.
		m.currentDocument = *l.prevDoc
		m.remoteBase = l.prevRemoteBase
		if m.pendingRestore != nil {
			m.histIdx = m.restoreFromIdx
			m.pendingRestore = nil
		}
	case m.pendingSession != nil && m.renderedPath == "":
		// A session-restore load: no previous document. The
		// saved session on disk is untouched (the stack was
		// never adopted), so the next start retries it.
		m.pendingSession = nil
		m.pendingRemoteResume = ""
		return func() tea.Msg { return exitPagerMsg{} }, true
	case m.renderedPath == "" && m.pendingRemoteResume != "":
		// The startup URL load.
		m.pendingRemoteResume = ""
		return func() tea.Msg { return exitPagerMsg{} }, true
	case m.pendingRestore != nil:
		// A history restore: back to the stop the reader came
		// from, the target stop kept for a later retry.
		m.histIdx = m.restoreFromIdx
		m.pendingRestore = nil
	}
	return nil, true
}
