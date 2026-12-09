package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Text selection (v1.3.0): a mouse drag over the rendered document
// selects a range of the rendered text, painted in reverse video;
// y copies it. The selection is anchored in content coordinates —
// a rendered line and a cell column within it, margins included —
// the same space link fragments use.

// textPoint is a position in the rendered content: a line index and
// a cell column within that line.
type textPoint struct {
	line, col int
}

// textSel is the pager's text-selection state. anchor is where the
// press landed; end is the current drag point (the cell under the
// pointer, included in the selection). active means a range is
// selected (painted, copyable); dragging means the button is still
// down.
type textSel struct {
	anchor, end   textPoint
	active        bool
	dragging      bool
	pressSet      bool
	pressX, pressY int
}

// ordered returns the selection range with start <= end.
func (s textSel) ordered() (start, end textPoint) {
	a, b := s.anchor, s.end
	if b.line < a.line || (b.line == a.line && b.col < a.col) {
		return b, a
	}
	return a, b
}

// screenToContent maps a screen cell to a content position, clamped
// to the document. Screen row y shows content line y+YOffset.
func (m *pagerModel) screenToContent(x, y int) textPoint {
	line := y + m.viewport.YOffset()
	if line < 0 {
		line = 0
	}
	if n := m.viewport.TotalLineCount(); n > 0 && line >= n {
		line = n - 1
	}
	if x < 0 {
		x = 0
	}
	return textPoint{line: line, col: x}
}

// pressAt records a left-button press at screen cell (x, y): the
// anchor of a potential drag. Any existing selection is superseded.
// Nothing is followed yet — a press becomes a click (follow) or a
// drag (select) only when its motion and release are known.
func (m *pagerModel) pressAt(x, y int) {
	had := m.tsel.active
	m.tsel.pressSet = true
	m.tsel.pressX, m.tsel.pressY = x, y
	m.tsel.dragging = false
	m.tsel.active = false
	m.tsel.anchor = m.screenToContent(x, y)
	m.tsel.end = m.tsel.anchor
	if had {
		m.refreshContent()
	}
}

// dragTo extends the drag to screen cell (x, y). A motion event with
// no recorded press is how some terminals (Windows Terminal via
// ConPTY) report the press itself — the motion bit hides the click —
// so it is treated as the press. While the pointer sits on the
// first or last viewport row the view scrolls one line per event
// and the drag end follows the edge.
func (m *pagerModel) dragTo(x, y int) {
	if !m.tsel.pressSet {
		m.pressAt(x, y)
		return
	}
	if !m.tsel.dragging {
		if x == m.tsel.pressX && y == m.tsel.pressY {
			return // still a potential click
		}
		m.tsel.dragging = true
		m.tsel.active = true
		if m.selIdx >= 0 {
			m.selIdx = -1 // the text selection supersedes the walk's
		}
	}
	if y <= 0 && m.viewport.YOffset() > 0 {
		m.viewport.SetYOffset(m.viewport.YOffset() - 1)
	} else if y >= m.viewport.Height()-1 {
		maxOff := max(m.viewport.TotalLineCount()-m.viewport.Height(), 0)
		if m.viewport.YOffset() < maxOff {
			m.viewport.SetYOffset(m.viewport.YOffset() + 1)
		}
	}
	m.tsel.end = m.screenToContent(x, y)
	m.refreshContent()
}

// releaseAt completes a press at screen cell (x, y). A drag leaves
// its selection in place; a press released on its own cell is a
// click and follows the link there, as a click did before v1.3.0 —
// only the timing moved, from press to release. A release on a
// different cell with no motion events in between completes as a
// selection spanning the two cells.
func (m *pagerModel) releaseAt(x, y int) (tea.Cmd, bool) {
	if !m.tsel.pressSet {
		return nil, false
	}
	m.tsel.pressSet = false
	wasDragging := m.tsel.dragging
	m.tsel.dragging = false
	switch {
	case wasDragging:
		m.tsel.end = m.screenToContent(x, y)
		m.refreshContent()
		return nil, true
	case x == m.tsel.pressX && y == m.tsel.pressY:
		return m.handleLinkClick(x, y)
	default:
		m.tsel.active = true
		if m.selIdx >= 0 {
			m.selIdx = -1
		}
		m.tsel.end = m.screenToContent(x, y)
		m.refreshContent()
		return nil, true
	}
}

// clearTextSelection drops the selection and repaints.
func (m *pagerModel) clearTextSelection() {
	if !m.tsel.active {
		m.tsel.dragging = false
		return
	}
	m.tsel.active = false
	m.tsel.dragging = false
	m.refreshContent()
}

// selectionFragStyles returns reverse-video fragments covering the
// selected range of the raw content, for the combined styling pass
// in refreshContent. pm maps the content's plain text.
func (m *pagerModel) selectionFragStyles(pm plainMap) []fragStyle {
	if !m.tsel.active {
		return nil
	}
	start, end := m.tsel.ordered()
	plainLines := strings.Split(pm.plain, "\n")
	// Plain byte offset of each line's start.
	lineStart := make([]int, len(plainLines))
	off := 0
	for i, ln := range plainLines {
		lineStart[i] = off
		off += len(ln) + 1
	}
	var styled []fragStyle
	for line := start.line; line <= end.line && line < len(plainLines); line++ {
		pl := plainLines[line]
		c0, c1 := 0, runewidth.StringWidth(pl)
		if line == start.line {
			c0 = start.col
		}
		if line == end.line {
			c1 = end.col + 1 // the cell under the pointer is included
		}
		if c0 >= c1 {
			continue
		}
		b0 := lineStart[line] + cellOffset(pl, c0)
		b1 := lineStart[line] + cellOffset(pl, c1)
		if b1 <= b0 {
			continue
		}
		styled = append(styled, fragStyle{
			frag: spanFrag{
				line:   line,
				start:  pm.rawOfPlain[b0],
				end:    pm.rawOfPlain[b1],
				cstart: c0,
				cend:   c1,
			},
			on: revVideoOn, off: revVideoOff,
		})
	}
	return styled
}

// selectedText returns the selected plain text: one line per
// rendered line, trailing padding trimmed.
func (m *pagerModel) selectedText(pm plainMap) string {
	if !m.tsel.active {
		return ""
	}
	start, end := m.tsel.ordered()
	plainLines := strings.Split(pm.plain, "\n")
	var out []string
	for line := start.line; line <= end.line && line < len(plainLines); line++ {
		pl := plainLines[line]
		c0, c1 := 0, runewidth.StringWidth(pl)
		if line == start.line {
			c0 = start.col
		}
		if line == end.line {
			c1 = end.col + 1
		}
		out = append(out, strings.TrimRight(cellSlice(pl, c0, c1), " "))
	}
	return strings.Join(out, "\n")
}
