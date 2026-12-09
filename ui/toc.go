package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Table-of-contents side panel (design B1; B13 merged into it).
//
// The panel lists the document's headings in document order,
// indented by level, every entry a clickable link. The panel
// collapses; the tree never folds — the hierarchy is indentation
// alone. The entry for the section currently visible is
// highlighted: the deepest heading governing the viewport's top
// line, the same heading B12's breadcrumb bar will end at.
//
// The panel lives in the rendered content's left margin when
// the margin is wide enough — at least toc_min_margin columns
// (default 50) — open by default, its width the margin itself,
// the text unmoved. Below that it collapses to a 3-wide box at
// the left edge (v1.9.1: borders included, a lone `>` at its
// middle height), and expanding it opens it over the text
// (overlay mode). `t` toggles it in any state; a manual toggle
// overrides the space rule for the document until it is closed,
// is never stored in history or the session, and a resize does
// not override it. A document without headings (a code document
// included) has no panel and no strip.
//
// The open panel is boxed (v1.9.1): a light single-line border
// on all four sides, full viewport height and the panel's
// width, with entry text padded one cell from the edges inside
// the border.
//
// The panel is composited at View time, after the pan transform
// (design B9): it occupies the margin/strip columns independently
// of the horizontal offset and stays fixed while the text pans
// beneath it. Its own scroll offset is independent of the
// text's: it follows the highlighted entry and the walk
// selection, and the mouse wheel over the panel scrolls the
// panel alone.

// tocEntry is one document-level heading in rendered
// coordinates: the content line its heading renders on, its
// level, and its text as authored.
type tocEntry struct {
	line  int
	level int
	text  string
}

// tocOverride is the reader's manual panel choice for the
// current document; while it is tocOvrAuto the space rule
// decides.
type tocOverride int

const (
	tocOvrAuto tocOverride = iota
	tocOvrOpen
	tocOvrClosed
)

// tocPressKind is a mouse press the panel claimed: on the
// collapsed strip, on an entry, on the panel's blank area, or —
// in overlay mode — on the text, where a click dismisses the
// panel instead of starting a text selection.
type tocPressKind int

const (
	tocPressNone tocPressKind = iota
	tocPressStrip
	tocPressEntry
	tocPressBlank
	tocPressDismiss
)

// tocMinMargin resolves the panel's default-open threshold:
// the toc_min_margin config value, defaulting to 50.
func (m *pagerModel) tocMinMargin() int {
	if m.common != nil && m.common.cfg.TocMinMargin >= 1 {
		return m.common.cfg.TocMinMargin
	}
	return 50
}

// tocRoomy reports whether the current document's margin can
// hold the panel: the space rule's condition.
func (m *pagerModel) tocRoomy() bool {
	return m.margin >= m.tocMinMargin()
}

// tocOpen reports whether the panel is open — in the margin or
// over the text — rather than collapsed to its strip.
func (m *pagerModel) tocOpen() bool {
	if len(m.toc) == 0 {
		return false
	}
	switch m.tocOverride {
	case tocOvrOpen:
		return true
	case tocOvrClosed:
		return false
	default:
		return m.tocRoomy()
	}
}

// tocOverlay reports whether the open panel lies over the text:
// it is open without the margin to hold it.
func (m *pagerModel) tocOverlay() bool {
	return m.tocOpen() && !m.tocRoomy()
}

// tocPanelWidth is the open panel's width in cells: the margin
// itself when there is room for it; over the text, the width it
// would need — the threshold — capped by the terminal.
func (m *pagerModel) tocPanelWidth() int {
	if !m.tocOpen() {
		return 0
	}
	if m.tocRoomy() {
		return m.margin
	}
	return min(m.tocMinMargin(), m.viewport.Width())
}

// tocStripWidth is the collapsed panel's width in cells: a
// 3-wide box, borders included (v1.9.1).
const tocStripWidth = 3

// tocOcclusion is the width of the left-edge region the panel
// or its strip occupies. Text under it is not visible, so the
// link walk's horizontal window starts past it (design B9/B1).
func (m *pagerModel) tocOcclusion() int {
	if len(m.toc) == 0 {
		return 0
	}
	if m.tocOpen() {
		return m.tocPanelWidth()
	}
	return tocStripWidth // the collapsed strip's box
}

// tocVisibleRows is the number of entry rows the open panel
// shows: the viewport's height minus the box's top and bottom
// borders and the padding rows inside them (v1.9.1). A panel
// too narrow for a box (under 5 cells) shows entries on every
// row instead.
func (m *pagerModel) tocVisibleRows() int {
	h := m.viewport.Height()
	if m.tocOpen() && m.tocPanelWidth() >= 5 {
		h -= 4
	}
	if h < 1 {
		return 1
	}
	return h
}

// tocCurrent is the entry for the section currently visible:
// the deepest heading at or above the viewport's top line, or
// -1 when the top line precedes every heading.
func (m *pagerModel) tocCurrent() int {
	top := m.viewport.YOffset()
	cur := -1
	for i, e := range m.toc {
		if e.line > top {
			break
		}
		cur = i
	}
	return cur
}

// clampTocOffset keeps the panel's scroll offset in range.
func (m *pagerModel) clampTocOffset() {
	if m.viewport.Height() <= 0 {
		return
	}
	if maxOff := max(0, len(m.toc)-m.tocVisibleRows()); m.tocOffset > maxOff {
		m.tocOffset = maxOff
	}
	if m.tocOffset < 0 {
		m.tocOffset = 0
	}
}

// syncTocPanel re-anchors the panel after the view moved. A
// change of the current section ends a manual panel scroll; the
// offset then follows the walk selection when there is one,
// else the highlighted entry, keeping it visible.
func (m *pagerModel) syncTocPanel() {
	if len(m.toc) == 0 {
		return
	}
	if cur := m.tocCurrent(); cur != m.tocCur {
		m.tocCur = cur
		m.tocFree = false
	}
	if h := m.tocVisibleRows(); m.viewport.Height() > 0 && !m.tocFree {
		anchor := m.tocCur
		if m.tocSel >= 0 {
			anchor = m.tocSel
		}
		if anchor >= 0 {
			if anchor < m.tocOffset {
				m.tocOffset = anchor
			} else if anchor >= m.tocOffset+h {
				m.tocOffset = anchor - h + 1
			}
		}
	}
	m.clampTocOffset()
}

// syncTocAfterScroll runs after a message the walk did not
// initiate may have scrolled the text: the scroll ends a panel
// selection — the walk is back in the text — and re-anchors the
// panel to the current section.
func (m *pagerModel) syncTocAfterScroll(yBefore int) {
	if m.viewport.YOffset() == yBefore {
		return
	}
	m.tocSel = -1
	m.syncTocPanel()
}

// resetTocPanel returns the panel state to its per-document
// defaults: the space rule decides, nothing is selected, and
// the offset derives from the anchoring rules.
func (m *pagerModel) resetTocPanel() {
	m.tocSel = -1
	m.tocSavedSel = -1
	m.tocOffset = 0
	m.tocOverride = tocOvrAuto
	m.tocFree = false
	m.tocCur = -2 // no sync has run for this document yet
	m.tocPress = tocPressNone
}

// toggleTocPanel implements the `t` key: the panel opens or
// collapses, and the manual choice overrides the space rule
// for this document.
func (m *pagerModel) toggleTocPanel() {
	if len(m.toc) == 0 {
		return
	}
	if m.tocOpen() {
		m.tocOverride = tocOvrClosed
		m.tocSel = -1
	} else {
		m.tocOverride = tocOvrOpen
		m.tocFree = false
		m.syncTocPanel()
	}
}

// collapseTocPanel closes the panel from overlay mode — an
// entry followed, Esc, a click on the text, the walk leaving —
// back to its strip.
func (m *pagerModel) collapseTocPanel() {
	m.tocOverride = tocOvrClosed
	m.tocSel = -1
}

// scrollTocPanel scrolls the panel by delta entries (the mouse
// wheel over the panel): a manual scroll, which holds until the
// current section changes or the walk enters the panel.
func (m *pagerModel) scrollTocPanel(delta int) {
	m.tocOffset += delta
	m.tocFree = true
	m.clampTocOffset()
}

// moveTocSelection moves the link walk within the panel: down
// and up move entry to entry (clamped at the ends), right
// returns to the text without following, left goes nowhere —
// the panel is the left edge. It always consumes the key.
func (m *pagerModel) moveTocSelection(dir linkDir) bool {
	switch dir {
	case dirDown:
		if m.tocSel < len(m.toc)-1 {
			m.tocSel++
			m.tocFree = false
			m.syncTocPanel()
		}
	case dirUp:
		if m.tocSel > 0 {
			m.tocSel--
			m.tocFree = false
			m.syncTocPanel()
		}
	case dirRight:
		m.leaveTocPanel()
	}
	return true
}

// leaveTocPanel returns the walk to the text, restoring the
// selection that was current when the panel was entered —
// exactly, including there having been none (v1.9.1). Leaving
// in overlay mode collapses the panel — a settled trigger.
func (m *pagerModel) leaveTocPanel() {
	overlay := m.tocOverlay()
	m.tocSel = -1
	if overlay {
		m.tocOverride = tocOvrClosed
	}
	m.restoreTocSelection()
}

// restoreTocSelection puts back the text selection remembered
// when the walk entered the panel (design B1, v1.9.1): the
// exits that restore are Right and Esc-dismiss in overlay
// mode. The text cannot scroll or pan while the walk is in
// the panel, so the remembered link is exactly where it was.
func (m *pagerModel) restoreTocSelection() {
	m.selIdx = m.tocSavedSel
	if m.selIdx >= len(m.links) {
		m.selIdx = -1
	}
	if m.selIdx >= 0 {
		m.ensureSelectionVisibleX()
	}
	m.refreshContent()
}

// enterTocPanel moves the walk into the panel, remembering the
// text selection current at this moment for the restoring
// exits (v1.9.1). A collapsed panel expands to admit the walk —
// in overlay mode where the margin cannot hold it. The
// selection lands on the current visible section's entry (the
// first entry when the view precedes every heading). Entry
// replaces the horizontal pan the Left key would otherwise fall
// through to (design B9).
func (m *pagerModel) enterTocPanel() {
	if len(m.toc) == 0 {
		return
	}
	m.tocSavedSel = m.selIdx
	if !m.tocOpen() {
		m.tocOverride = tocOvrOpen
	}
	m.selIdx = -1
	idx := m.tocCurrent()
	if idx < 0 {
		idx = 0
	}
	m.tocSel = idx
	m.tocFree = false
	m.syncTocPanel()
	// The text link's highlight comes off; the panel selection
	// is painted at View time.
	m.refreshContent()
}

// followTocEntry follows the panel entry at idx: an anchor jump
// to its heading's line, by line rather than slug, so duplicate
// headings land on their own instance (design B6 stop
// semantics). Following in overlay mode collapses the panel.
func (m *pagerModel) followTocEntry(idx int) (tea.Cmd, bool) {
	if idx < 0 || idx >= len(m.toc) {
		return nil, false
	}
	line := m.toc[idx].line
	if m.tocOverlay() {
		m.tocOverride = tocOvrClosed
	}
	m.tocSel = -1
	return m.jumpToLine(line)
}

// tocEntryAtRow maps a screen row to the panel entry shown on
// it, or -1: the box's border rows and padding rows carry no
// entry (v1.9.1).
func (m *pagerModel) tocEntryAtRow(y int) int {
	erow := y
	if m.tocPanelWidth() >= 5 {
		erow = y - 2 // the top border and the padding row
	}
	if erow < 0 || erow >= m.tocVisibleRows() {
		return -1
	}
	if idx := m.tocOffset + erow; idx >= 0 && idx < len(m.toc) {
		return idx
	}
	return -1
}

// tocPressAt records a left-button press that landed on the
// panel, its strip, or — in overlay mode — on the text, and
// reports whether the press was claimed. A claimed press never
// starts a text selection.
func (m *pagerModel) tocPressAt(x, y int) bool {
	if len(m.toc) == 0 || y < 0 || y >= m.viewport.Height() {
		return false
	}
	switch {
	case m.tocOpen() && x < m.tocPanelWidth():
		m.tocPressRow = y
		if m.tocEntryAtRow(y) >= 0 {
			m.tocPress = tocPressEntry
		} else {
			m.tocPress = tocPressBlank
		}
		return true
	case !m.tocOpen() && x < tocStripWidth:
		m.tocPress = tocPressStrip
		m.tocPressRow = y
		return true
	case m.tocOverlay():
		m.tocPress = tocPressDismiss
		m.tocPressRow = y
		return true
	}
	return false
}

// tocReleaseAt completes a press claimed by tocPressAt: a strip
// click expands the panel, an entry click follows the entry, a
// text click in overlay mode dismisses the panel. The press is
// consumed either way; the second result reports that.
func (m *pagerModel) tocReleaseAt(x, y int) (tea.Cmd, bool) {
	kind, row := m.tocPress, m.tocPressRow
	m.tocPress = tocPressNone
	switch kind {
	case tocPressStrip:
		if x < tocStripWidth {
			m.tocOverride = tocOvrOpen
			m.tocFree = false
			m.syncTocPanel()
		}
		return nil, true
	case tocPressEntry:
		if y == row && x < m.tocPanelWidth() {
			if idx := m.tocEntryAtRow(row); idx >= 0 {
				return m.followTocEntry(idx)
			}
		}
		return nil, true
	case tocPressBlank:
		return nil, true
	case tocPressDismiss:
		m.collapseTocPanel()
		return nil, true
	}
	return nil, false
}

// The current section's entry is white, bold and underlined
// (v1.9.1; colour 255, the colour Paulo's stylesheet gives
// links). The collapsed strip's `>` carries the same style —
// it reads as a link. The walk selection stays reverse video
// and covers this style where the two marks coincide.
const (
	tocCurrentStyleOn  = "\x1b[38;5;255m\x1b[1m\x1b[4m"
	tocCurrentStyleOff = "\x1b[0m"
)

// paintTocPanel composites the panel — or, collapsed, its
// strip — into the viewport's painted lines. It runs at View
// time, on the pan transform's output, so the panel stays fixed
// while the text pans beneath it, and in margin mode it
// occupies exactly the margin the content was rendered with:
// the text layout is identical whether the panel is open or
// closed.
func (m pagerModel) paintTocPanel(view string) string {
	if len(m.toc) == 0 {
		return view
	}
	h := m.viewport.Height()
	if h <= 0 {
		return view
	}
	lines := strings.Split(view, "\n")
	if m.tocOpen() {
		pw := m.tocPanelWidth()
		if pw <= 0 {
			return view
		}
		for r := 0; r < h && r < len(lines); r++ {
			lines[r] = replaceCells(lines[r], 0, pw, m.tocBoxRow(r, h, pw))
		}
		return strings.Join(lines, "\n")
	}
	// Collapsed: the strip's 3-wide box down the left edge.
	for r := 0; r < h && r < len(lines); r++ {
		lines[r] = replaceCells(lines[r], 0, tocStripWidth, tocStripRow(r, h))
	}
	return strings.Join(lines, "\n")
}

// tocBoxRow renders one row of the open panel's box (v1.9.1):
// the top and bottom borders, a padding row inside each, and
// between them the entry rows — the left and right borders with
// one cell of padding inside them, so entry text sits two cells
// in from the panel's edge and the entry area is panel width − 4
// cells wide. Rows past the last entry are blank — in overlay
// mode they still cover the text beneath.
func (m pagerModel) tocBoxRow(row, h, pw int) string {
	if pw < 5 {
		// Too narrow for a box: the entry text takes the row.
		return "\x1b[0m" + m.tocEntryText(row, pw) + "\x1b[0m"
	}
	inner := max(0, pw-2)
	switch {
	case row == 0:
		return "\x1b[0m┌" + strings.Repeat("─", inner) + "┐\x1b[0m"
	case row == h-1:
		return "\x1b[0m└" + strings.Repeat("─", inner) + "┘\x1b[0m"
	case row == 1 || row == h-2:
		return "\x1b[0m│" + strings.Repeat(" ", inner) + "│\x1b[0m"
	default:
		return "\x1b[0m│ " + m.tocEntryText(row-2, max(0, pw-4)) + " │\x1b[0m"
	}
}

// tocEntryText renders one entry row's text at the given width:
// the entry indented by level, truncated plainly at the edge
// and padded to the width. The entry the walk is on is reverse
// video, as a selected link is; the current section's entry is
// white, bold and underlined.
func (m pagerModel) tocEntryText(erow, w int) string {
	idx := m.tocOffset + erow
	if idx < 0 || idx >= len(m.toc) {
		return strings.Repeat(" ", w)
	}
	e := m.toc[idx]
	plain := strings.Repeat(" ", (e.level-1)*2) + e.text
	if width := runewidth.StringWidth(plain); width > w {
		plain = cellSlice(plain, 0, w)
	} else if width < w {
		plain += strings.Repeat(" ", w-width)
	}
	switch {
	case idx == m.tocSel:
		return revVideoOn + plain + revVideoOff
	case idx == m.tocCurrent():
		return tocCurrentStyleOn + plain + tocCurrentStyleOff
	default:
		return plain
	}
}

// tocStripRow renders one row of the collapsed panel's box
// (v1.9.1): 3 cells wide, borders included, full height, with a
// single `>` — styled as a link — on the vertically middle row.
func tocStripRow(row, h int) string {
	switch {
	case row == 0:
		return "\x1b[0m┌─┐\x1b[0m"
	case h > 1 && row == h-1:
		return "\x1b[0m└─┘\x1b[0m"
	case row == h/2:
		return "\x1b[0m│" + tocCurrentStyleOn + ">" + tocCurrentStyleOff + "│\x1b[0m"
	default:
		return "\x1b[0m│ │\x1b[0m"
	}
}
