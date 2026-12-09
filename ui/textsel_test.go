package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// selectionPager returns a pager holding fixed rendered content, so
// selection geometry can be tested against known lines and columns.
func selectionPager(t *testing.T) pagerModel {
	t.Helper()
	common := &commonModel{width: 80, height: 24, cwd: t.TempDir(), styles: newStyles(true)}
	m := newPagerModel(common)
	m.setSize(80, 24)
	m.cleanContent = "  ## Heading\n" +
		"\n" +
		"  alpha beta gamma\n" +
		"  delta epsilon zeta\n"
	m.refreshContent()
	return m
}

func TestTextSelectionDragSelectsAndCopies(t *testing.T) {
	m := selectionPager(t)

	// Press on the "a" of alpha (line 2, col 2), drag to line 3
	// col 9, release there.
	m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
	if m.tsel.active {
		t.Fatal("press alone activated a selection")
	}
	m, _ = m.update(tea.MouseMotionMsg{X: 10, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 9, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 9, Y: 3, Button: tea.MouseLeft})

	if !m.tsel.active {
		t.Fatal("drag produced no selection")
	}
	start, end := m.tsel.ordered()
	if start != (textPoint{2, 2}) || end != (textPoint{3, 9}) {
		t.Fatalf("range = %v..%v, want {2 2}..{3 9}", start, end)
	}
	got := m.selectedText(buildPlainMap(m.cleanContent))
	want := "alpha beta gamma\n  delta ep"
	if got != want {
		t.Errorf("selectedText = %q, want %q", got, want)
	}
	// The painted view reverses the selected text.
	if view := m.View(); !strings.Contains(view, revVideoOn+"alpha") {
		t.Errorf("view does not reverse the selection start; view:\n%q", view)
	}
}

func TestTextSelectionBackwardDrag(t *testing.T) {
	m := selectionPager(t)
	// Press low, drag up: the range normalises.
	m, _ = m.update(tea.MouseClickMsg{X: 9, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	start, end := m.tsel.ordered()
	if start != (textPoint{2, 4}) || end != (textPoint{3, 9}) {
		t.Fatalf("range = %v..%v, want {2 4}..{3 9}", start, end)
	}
	got := m.selectedText(buildPlainMap(m.cleanContent))
	want := "pha beta gamma\n  delta ep"
	if got != want {
		t.Errorf("selectedText = %q, want %q", got, want)
	}
}

func TestTextSelectionClickSelectsNothing(t *testing.T) {
	m := selectionPager(t)
	m, _ = m.update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if m.tsel.active {
		t.Error("a plain click left a text selection active")
	}
}

func TestTextSelectionEscAndWheelClear(t *testing.T) {
	m := selectionPager(t)
	drag := func(m pagerModel) pagerModel {
		m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseMotionMsg{X: 8, Y: 2, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseReleaseMsg{X: 8, Y: 2, Button: tea.MouseLeft})
		return m
	}
	m = drag(m)
	if !m.tsel.active {
		t.Fatal("drag produced no selection")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.tsel.active {
		t.Error("Esc did not clear the selection")
	}
	m = drag(m)
	m, _ = m.update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.tsel.active {
		t.Error("wheel scroll did not clear the selection")
	}
}
