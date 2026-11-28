package ui

import (
	"strings"
	"testing"
)

func plainOf(s string) string {
	return buildPlainMap(s).plain
}

func TestBuildPlainMap(t *testing.T) {
	in := "a \x1b[1mbold\x1b[0m \x1b]8;;https://x\x07link\x1b]8;;\x07 z\nnext"
	pm := buildPlainMap(in)
	if pm.plain != "a bold link z\nnext" {
		t.Fatalf("plain = %q", pm.plain)
	}
	// Every plain offset maps back to the raw byte that produced it.
	for i := 0; i < len(pm.plain); i++ {
		if in[pm.rawOfPlain[i]] != pm.plain[i] {
			t.Fatalf("offset map broken at plain %d", i)
		}
	}
}

func TestBuildLinkedContentStripsSuffix(t *testing.T) {
	rendered := "See \x1b[4mJeremiah\x1b[0m \x1b[2mbible/Jeremiah.md\x1b[0m now.\n"
	links := []srcLink{{text: "Jeremiah", dest: "bible/Jeremiah.md", start: 4}}
	out := buildLinkedContent(rendered, links, nil, 0)
	if got := plainOf(out.content); got != "See Jeremiah now.\n" {
		t.Fatalf("content plain = %q", got)
	}
	if len(out.links) != 1 {
		t.Fatalf("links = %d, want 1", len(out.links))
	}
	l := out.links[0]
	if l.kind != kindFile || len(l.frags) != 1 {
		t.Fatalf("link = %+v", l)
	}
	frag := out.content[l.frags[0].start:l.frags[0].end]
	if got := buildPlainMap(frag).plain; got != "Jeremiah" {
		t.Fatalf("frag plain = %q, want Jeremiah (frag raw %q)", got, frag)
	}
}

func TestBuildLinkedContentAnchorHasNoSuffix(t *testing.T) {
	rendered := "Go to \x1b[4mTop\x1b[0m please.\n"
	links := []srcLink{{text: "Top", dest: "#top", start: 6}}
	out := buildLinkedContent(rendered, links, []headingInfo{{text: "Top", slug: "top"}}, 0)
	if got := plainOf(out.content); got != "Go to Top please.\n" {
		t.Fatalf("content plain = %q", got)
	}
	if len(out.links) != 1 || out.links[0].kind != kindAnchor {
		t.Fatalf("links = %+v", out.links)
	}
	if line, ok := out.anchors["top"]; !ok || line != 0 {
		t.Fatalf("anchors = %v", out.anchors)
	}
}

func TestBuildLinkedContentMarginAndWrap(t *testing.T) {
	// A link text wrapped across two lines, with a 2-space margin.
	rendered := "John\n  Mark went home.\n"
	links := []srcLink{{text: "John Mark", dest: "john-mark.md", start: 0}}
	out := buildLinkedContent(rendered, links, nil, 2)
	if len(out.links) != 1 {
		t.Fatalf("links = %d, want 1", len(out.links))
	}
	l := out.links[0]
	if len(l.frags) != 2 {
		t.Fatalf("frags = %d, want 2 (wrapped link)", len(l.frags))
	}
	if got := out.content[l.frags[0].start:l.frags[0].end]; got != "John" {
		t.Fatalf("frag0 = %q", got)
	}
	if got := out.content[l.frags[1].start:l.frags[1].end]; got != "Mark" {
		t.Fatalf("frag1 = %q", got)
	}
	lines := strings.Split(out.content, "\n")
	if !strings.HasPrefix(lines[0], "  ") || !strings.HasPrefix(lines[1], "  ") {
		t.Fatalf("margin missing: %q", lines)
	}
}

func TestHighlightLink(t *testing.T) {
	content := "See Jeremiah now.\n"
	link := docLink{frags: []spanFrag{{line: 0, start: 4, end: 12}}}
	got := highlightLink(content, link)
	want := "See " + revVideoOn + "Jeremiah" + revVideoOff + " now.\n"
	if got != want {
		t.Fatalf("highlight = %q, want %q", got, want)
	}
}

func TestFindMatchWhitespace(t *testing.T) {
	plain := "the John\n   Mark chronicles"
	start, end, ok := findMatch(plain, 0, "John Mark")
	if !ok || plain[start:end] != "John\n   Mark" {
		t.Fatalf("findMatch = %d,%d,%v (%q)", start, end, ok, plain[start:end])
	}
}
