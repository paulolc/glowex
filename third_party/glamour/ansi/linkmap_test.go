package ansi

import (
	"testing"
)

const (
	oscOpen  = "\x1b]8;;https://example.com\x1b\\"
	oscClose = "\x1b]8;;\x1b\\"
)

func fragCount(links []Link, i int) int {
	if i >= len(links) {
		return -1
	}
	return len(links[i].Fragments)
}

func TestExtractLinksProseWrap(t *testing.T) {
	s := "See " + oscOpen + "a very long link" + oscClose + "\n" +
		"    " + oscOpen + "wrapped part" + oscClose + " in prose."
	links := ExtractLinks(s)
	if len(links) != 1 || fragCount(links, 0) != 2 {
		t.Fatalf("expected 1 link with 2 fragments, got %+v", links)
	}
}

func TestExtractLinksTableCellWrap(t *testing.T) {
	// A link wrapped inside a table cell: the rest of the row intervenes
	// between the two fragments, and the continuation starts in the same
	// column as the first fragment.
	s := "┃ " + oscOpen + "Work Assignment" + oscClose + " │ other text ┃\n" +
		"┃ " + oscOpen + "Start Here" + oscClose + "      │            ┃"
	links := ExtractLinks(s)
	if len(links) != 1 || fragCount(links, 0) != 2 {
		t.Fatalf("expected 1 link with 2 fragments, got %+v", links)
	}
	f := links[0].Fragments
	if f[0].Line != 0 || f[1].Line != 1 || f[0].Start != f[1].Start {
		t.Fatalf("unexpected fragments: %+v", f)
	}
}

func TestExtractLinksBlockquoteWrap(t *testing.T) {
	// A link wrapped inside a blockquote: the quote's indent token
	// intervenes between the two fragments.
	s := "│ Raw: " + oscOpen + "2024-08-30-" + oscClose + "\n" +
		"│ " + oscOpen + "introduction" + oscClose + " Updated"
	links := ExtractLinks(s)
	if len(links) != 1 || fragCount(links, 0) != 2 {
		t.Fatalf("expected 1 link with 2 fragments, got %+v", links)
	}
}

func TestExtractLinksDistinctLinksStaySeparate(t *testing.T) {
	// Two distinct links to the same destination on adjacent lines, with
	// ordinary text between them and different start columns.
	s := "see " + oscOpen + "one" + oscClose + " and\n" +
		"then " + oscOpen + "two" + oscClose + " here"
	links := ExtractLinks(s)
	if len(links) != 2 {
		t.Fatalf("expected 2 links, got %+v", links)
	}
}

func TestExtractLinksSeparatedByBlankLine(t *testing.T) {
	// Same column, same destination, but not on the immediately
	// following line: no continuation.
	s := "┃ " + oscOpen + "First" + oscClose + " ┃\n\n" +
		"┃ " + oscOpen + "Second" + oscClose + " ┃"
	links := ExtractLinks(s)
	if len(links) != 2 {
		t.Fatalf("expected 2 links, got %+v", links)
	}
}
