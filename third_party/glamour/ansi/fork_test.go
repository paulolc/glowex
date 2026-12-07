package ansi

import (
	"strings"
	"testing"
)

func TestParseHyperlink(t *testing.T) {
	for _, tc := range []struct {
		seq string
		url string
		ok  bool
	}{
		{"\x1b]8;;https://example.com\a", "https://example.com", true},
		{"\x1b]8;id=42;https://example.com\a", "https://example.com", true},
		{"\x1b]8;id=42;https://example.com\x1b\\", "https://example.com", true},
		{"\x1b]8;;\a", "", true},                                    // hyperlink reset
		{"\x1b]8;;\x1b\\", "", true},                                // hyperlink reset (ST)
		{"\x1b]8;id=42;https://x/a;b=c\a", "https://x/a;b=c", true}, // URL with semicolon
		{"\x1b]0;title\a", "", false},                               // OSC 0 is not a hyperlink
		{"\x1b[0m", "", false},
	} {
		url, ok := parseHyperlink(tc.seq)
		if ok != tc.ok || url != tc.url {
			t.Errorf("parseHyperlink(%q) = (%q, %v), want (%q, %v)", tc.seq, url, ok, tc.url, tc.ok)
		}
	}
}

func TestScanEscape(t *testing.T) {
	for _, tc := range []struct {
		in   string
		seq  string
		next int
	}{
		{"\x1b[38;5;252mrest", "\x1b[38;5;252m", len("\x1b[38;5;252m")},
		{"\x1b]8;;https://x\a]", "\x1b]8;;https://x\a", len("\x1b]8;;https://x\a")},
		{"\x1b]8;;u\x1b\\x", "\x1b]8;;u\x1b\\", len("\x1b]8;;u\x1b\\")},
		{"\x1bPq;sixel-data\x1b\\tail", "\x1bPq;sixel-data\x1b\\", len("\x1bPq;sixel-data\x1b\\")},
		{"\x1b_Ga=f,f=100\x1b\\tail", "\x1b_Ga=f,f=100\x1b\\", len("\x1b_Ga=f,f=100\x1b\\")},
		{"\x1bMrest", "\x1bM", len("\x1bM")},
		{"\x1b", "\x1b", len("\x1b")}, // unterminated
	} {
		seq, next := scanEscape(tc.in, 0)
		if seq != tc.seq || next != tc.next {
			t.Errorf("scanEscape(%q) = (%q, %d), want (%q, %d)", tc.in, seq, next, tc.seq, tc.next)
		}
	}
}

func TestScanLine(t *testing.T) {
	ls := scanLine("ab\x1b[1m│\x1b[0mcd")
	if ls.visible != "ab│cd" {
		t.Errorf("visible = %q, want %q", ls.visible, "ab│cd")
	}
	if got := ls.visibleWidth(); got != 5 {
		t.Errorf("width = %d, want 5", got)
	}
	cols := ls.columnsOfRune('│')
	if len(cols) != 1 || cols[0] != 2 {
		t.Errorf("columnsOfRune(│) = %v, want [2]", cols)
	}
	if got := ls.sgrAt(strings.Index(ls.visible, "│")); got != "\x1b[1m" {
		t.Errorf("sgrAt = %q, want \x1b[1m", got)
	}

	// Wide runes occupy two cells.
	ls = scanLine("中文x")
	if got := ls.visibleWidth(); got != 5 {
		t.Errorf("width = %d, want 5", got)
	}
	if c, ok := ls.cellAt(2); !ok || c.col != 2 {
		t.Errorf("cellAt(2) = %+v, ok=%v", c, ok)
	}
}

func TestReplaceCells(t *testing.T) {
	ls := scanLine("a\x1b[48;5;63m│\x1b[0mb\x1b[48;5;63m│\x1b[0mc")
	got := ls.replaceCells([]int{1, 3}, "┃", "L", "R")
	// The escapes wrapping each replaced rune are preserved.
	want := "La\x1b[48;5;63m┃\x1b[0mb\x1b[48;5;63m┃\x1b[0mcR"
	if got != want {
		t.Errorf("replaceCells = %q, want %q", got, want)
	}
}

func TestExtractLinks(t *testing.T) {
	const openA = "\x1b]8;id=1;https://a.example\a"
	const openB = "\x1b]8;id=2;https://b.example\a"
	const close = "\x1b]8;;\a"

	t.Run("simple", func(t *testing.T) {
		links := ExtractLinks("xx" + openA + "link" + close + " yy")
		if len(links) != 1 {
			t.Fatalf("expected 1 link, got %+v", links)
		}
		l := links[0]
		if l.Destination != "https://a.example" {
			t.Errorf("destination = %q", l.Destination)
		}
		if len(l.Fragments) != 1 || l.Fragments[0] != (LinkFragment{Line: 0, Start: 2, End: 6}) {
			t.Errorf("fragments = %+v", l.Fragments)
		}
	})

	t.Run("wrapped continuation merges", func(t *testing.T) {
		// A link wrapped by the writers: close at end of line, re-open
		// on the next line after only spaces.
		s := "x " + openA + "li" + close + "   \n  " + openA + "nk" + close + " y"
		links := ExtractLinks(s)
		if len(links) != 1 {
			t.Fatalf("expected the wrapped pieces to merge into 1 link, got %+v", links)
		}
		if len(links[0].Fragments) != 2 {
			t.Fatalf("expected 2 fragments, got %+v", links[0].Fragments)
		}
		if links[0].Fragments[0] != (LinkFragment{Line: 0, Start: 2, End: 4}) {
			t.Errorf("fragment 0 = %+v", links[0].Fragments[0])
		}
		if links[0].Fragments[1] != (LinkFragment{Line: 1, Start: 2, End: 4}) {
			t.Errorf("fragment 1 = %+v", links[0].Fragments[1])
		}
	})

	t.Run("text between separates", func(t *testing.T) {
		s := "x " + openA + "a" + close + " and " + openA + "b" + close
		links := ExtractLinks(s)
		if len(links) != 2 {
			t.Fatalf("expected 2 links, got %+v", links)
		}
	})

	t.Run("adjacent same destination merges", func(t *testing.T) {
		// A link's text and its printed destination are two spans of
		// one link, separated only by a space.
		s := "x " + openA + "text" + close + " " + openA + "https://a.example" + close
		links := ExtractLinks(s)
		if len(links) != 1 {
			t.Fatalf("expected 1 link, got %+v", links)
		}
		if len(links[0].Fragments) != 2 {
			t.Fatalf("expected 2 fragments, got %+v", links[0].Fragments)
		}
	})

	t.Run("different destinations separate", func(t *testing.T) {
		s := "x " + openA + "a" + close + " " + openB + "b" + close
		links := ExtractLinks(s)
		if len(links) != 2 {
			t.Fatalf("expected 2 links, got %+v", links)
		}
		if links[0].Destination != "https://a.example" || links[1].Destination != "https://b.example" {
			t.Errorf("destinations = %q, %q", links[0].Destination, links[1].Destination)
		}
	})

	t.Run("nested spans both reported", func(t *testing.T) {
		// An image inside a link: its hyperlink opens and closes within
		// the link's.
		s := "x " + openA + "a" + openB + "img" + close + "b" + close + " y"
		links := ExtractLinks(s)
		if len(links) != 2 {
			t.Fatalf("expected 2 links, got %+v", links)
		}
		if links[0].Destination != "https://a.example" {
			t.Errorf("outer link destination = %q", links[0].Destination)
		}
	})

	t.Run("zero width skipped", func(t *testing.T) {
		s := "x " + openA + close + " y"
		links := ExtractLinks(s)
		if len(links) != 0 {
			t.Errorf("expected zero-width spans to be skipped, got %+v", links)
		}
	})

	t.Run("wide runes advance columns", func(t *testing.T) {
		s := "中中" + openA + "链" + close
		links := ExtractLinks(s)
		if len(links) != 1 {
			t.Fatalf("expected 1 link, got %+v", links)
		}
		if f := links[0].Fragments[0]; f.Start != 4 || f.End != 6 {
			t.Errorf("fragment = %+v, want start 4 end 6 (wide runes count double)", f)
		}
	})
}

func TestExtraLinkIndex(t *testing.T) {
	idx := newExtraLinkIndex([]ExtraLink{
		{Text: "README.md", Destination: "short"},
		{Text: "docs/README.md", Destination: "long"},
		{Text: "", Destination: "empty"},
	})
	if idx == nil {
		t.Fatal("expected an index")
	}

	// The longest definition wins at overlapping positions.
	if def, ok := idx.match("docs/README.md is here"); !ok || def.Destination != "long" {
		t.Errorf("longest match: %+v ok=%v", def, ok)
	}
	if def, ok := idx.match("README.md alone"); !ok || def.Destination != "short" {
		t.Errorf("short match: %+v ok=%v", def, ok)
	}
	if _, ok := idx.match("no match here.md"); ok {
		t.Error("expected no match")
	}

	if newExtraLinkIndex(nil) != nil {
		t.Error("expected a nil index for no links")
	}
	if newExtraLinkIndex([]ExtraLink{{Text: ""}}) != nil {
		t.Error("expected a nil index when all texts are empty")
	}
}

func TestJunctionsToWidths(t *testing.T) {
	for _, tc := range []struct {
		junctions []int
		lineWidth int
		want      []int
		ok        bool
	}{
		{nil, 20, []int{20}, true},
		{[]int{5}, 20, []int{5, 14}, true},
		{[]int{5, 10}, 20, []int{5, 4, 9}, true},
		{[]int{5, 5}, 20, nil, false}, // overlapping
		{[]int{5}, 4, nil, false},     // past the line end
		{nil, -1, nil, false},
	} {
		got, ok := junctionsToWidths(tc.junctions, tc.lineWidth)
		if ok != tc.ok || len(got) != len(tc.want) {
			t.Errorf("junctionsToWidths(%v, %d) = (%v, %v), want (%v, %v)",
				tc.junctions, tc.lineWidth, got, ok, tc.want, tc.ok)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("junctionsToWidths(%v, %d) = %v, want %v",
					tc.junctions, tc.lineWidth, got, tc.want)
			}
		}
	}
}

func TestFrameScaffoldBorderGlyphs(t *testing.T) {
	b := frameScaffoldBorder()
	for _, g := range []string{b.Top, b.Bottom, b.Left, b.Right, b.Middle} {
		if len([]rune(g)) != 1 {
			t.Errorf("scaffold glyph %q must be one cell wide", g)
		}
	}
	// The separator markers must be distinct from each other, so the
	// header separator and row separator lines are told apart, and from
	// the content verticals.
	if b.Top == b.Bottom || b.Top == b.Left || b.Bottom == b.Left || b.Middle == b.Left {
		t.Error("scaffold glyphs must be distinct")
	}
}

func FuzzExtractLinks(f *testing.F) {
	f.Add("\x1b]8;;https://a.example\alink\x1b]8;;\a")
	f.Add("text \x1b]8;id=1;u\x1b\\li\x1b]8;;\a\n  \x1b]8;id=1;u\a\x1b[mnk\x1b]8;;\a")
	f.Add("\x1b]8;id=1;\x1b\\")
	f.Add("\x1bPq\x1b\\")
	f.Fuzz(func(t *testing.T, s string) {
		// ExtractLinks must scan arbitrary bytes without panicking,
		// and its result must satisfy its own invariants.
		for _, l := range ExtractLinks(s) {
			if len(l.Fragments) == 0 {
				t.Errorf("link %q without fragments", l.Destination)
			}
			for _, f := range l.Fragments {
				if f.Line < 0 || f.Start < 0 || f.End < f.Start {
					t.Errorf("fragment %+v", f)
				}
			}
		}
	})
}

func FuzzScanLine(f *testing.F) {
	f.Add("plain text")
	f.Add("a\x1b[1mb\x1b[0m中")
	f.Add("\x1b]8;;u\a\x1bP")
	f.Fuzz(func(t *testing.T, s string) {
		ls := scanLine(s)
		if ls.visible == "" && len(ls.cells) > 0 {
			t.Error("visible text lost")
		}
		if len(ls.offsets) != len(ls.visible)+1 {
			t.Errorf("offsets %d for visible %d", len(ls.offsets), len(ls.visible))
		}
		if len(ls.sgrs) != len(ls.visible)+1 {
			t.Errorf("sgrs %d for visible %d", len(ls.sgrs), len(ls.visible))
		}
	})
}
