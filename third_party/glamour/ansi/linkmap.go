package ansi

import (
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// A LinkFragment is the span of one visible piece of a rendered link: a
// wrapped link has one fragment per line it occupies.
type LinkFragment struct {
	// Line is the zero-based index of the output line the fragment is on.
	Line int
	// Start is the zero-based cell column the fragment starts at.
	Start int
	// End is the cell column just past the fragment's last cell, so the
	// fragment occupies the half-open range of columns [Start, End).
	End int
}

// A Link describes one link in rendered output: its destination and the
// fragments that locate its visible text. Entries appear in document order.
// Fragments of the same destination that are separated only by spaces (for
// example a link's text and its printed destination, or the pieces of a
// link wrapped across lines) belong to one entry, as do the pieces of a
// link wrapped inside a table cell or a blockquote; two adjacent links to
// the same destination can therefore share an entry.
type Link struct {
	// Destination is the link's URL, resolved against the renderer's base
	// URL.
	Destination string
	// Fragments locates the link's visible text in the rendered output:
	// each fragment is one line segment of the link.
	Fragments []LinkFragment
}

// openSpan tracks a hyperlink region whose OSC 8 open sequence has been
// seen but not yet closed.
type openSpan struct {
	url       string
	target    *Link
	fragIndex int
	startLine int
	startCol  int
	// truncated marks a span that met a newline without being closed, so
	// its fragment already ended at the newline.
	truncated bool
}

// linkScanner extracts the links of a rendered document by scanning its
// output: every OSC 8 hyperlink region becomes a link entry carrying its
// destination and the cell span of its visible text. Because glamour's
// writers close and re-open hyperlinks around wrapped lines, a link that
// spans several lines yields several regions of the same destination, which
// are merged into one entry as long as only spaces separate them.
//
// Two further continuation shapes are recognised, both on the line
// immediately after the previous fragment's line: a fragment that starts
// in the same column as the previous one (a link wrapped inside a table
// cell, where the rest of the row intervenes in the output), and a
// fragment separated from the previous one only by non-alphanumeric
// characters (a link wrapped inside a blockquote, where the quote's
// indent token intervenes). Both widen the ambiguity the space rule
// already accepts: two distinct links to the same destination can share
// an entry when they sit in those positions.
type linkScanner struct {
	links []*Link
	stack []openSpan

	// lastTarget is the entry of the most recently closed span, and
	// gapClean records whether only spaces (or nothing) have been written
	// since that close, so that a re-open of the same URL continues the
	// same link.
	lastTarget *Link
	gapClean   bool

	// lastEndLine and lastStartCol locate the most recently closed
	// span's fragment, and gapAlnum records whether a letter or digit
	// has been written since that close. Together they recognise the
	// table-cell and blockquote continuations described above.
	lastEndLine  int
	lastStartCol int
	gapAlnum     bool

	line int
	col  int
}

func (sc *linkScanner) openLink(url string) {
	if len(sc.stack) > 0 {
		// Nested hyperlink (e.g. an image inside a link): its fragment
		// may overlap the outer one's; both are reported.
		sc.push(url, sc.newLink(url))
		return
	}
	if sc.lastTarget != nil && sc.lastTarget.Destination == url && sc.continuesLast() {
		// The same link re-opened: a wrapped line, or the link's
		// printed destination right after its text. Continue the
		// entry.
		sc.push(url, sc.lastTarget)
		return
	}
	sc.push(url, sc.newLink(url))
}

// continuesLast reports whether a hyperlink opening at the scanner's
// current position continues the most recently closed span rather than
// starting a new link.
func (sc *linkScanner) continuesLast() bool {
	if sc.gapClean {
		return true
	}
	if sc.line != sc.lastEndLine+1 {
		return false
	}
	// A table-cell wrap: the continuation starts in the same column as
	// the previous fragment. A blockquote wrap: nothing alphanumeric
	// intervenes, only the quote's indent token and spaces.
	return sc.col == sc.lastStartCol || !sc.gapAlnum
}

func (sc *linkScanner) newLink(url string) *Link {
	l := &Link{Destination: url}
	sc.links = append(sc.links, l)
	return l
}

func (sc *linkScanner) push(url string, target *Link) {
	target.Fragments = append(target.Fragments, LinkFragment{
		Line:  sc.line,
		Start: sc.col,
	})
	sc.stack = append(sc.stack, openSpan{
		url:       url,
		target:    target,
		fragIndex: len(target.Fragments) - 1,
		startLine: sc.line,
		startCol:  sc.col,
	})
	sc.gapClean = false
}

func (sc *linkScanner) closeLink() {
	if len(sc.stack) == 0 {
		return
	}
	span := sc.stack[len(sc.stack)-1]
	sc.stack = sc.stack[:len(sc.stack)-1]
	if !span.truncated && sc.line == span.startLine {
		span.target.Fragments[span.fragIndex].End = sc.col
	}
	sc.lastTarget = span.target
	sc.gapClean = true
	sc.lastEndLine = span.startLine
	sc.lastStartCol = span.startCol
	sc.gapAlnum = false
}

func (sc *linkScanner) newline() {
	for i := range sc.stack {
		if !sc.stack[i].truncated && sc.line == sc.stack[i].startLine {
			// Hyperlinks are never left open across a newline by
			// glamour's writers, but be defensive: end any open
			// fragment at the newline.
			sc.stack[i].target.Fragments[sc.stack[i].fragIndex].End = sc.col
			sc.stack[i].truncated = true
		}
	}
	sc.line++
	sc.col = 0
}

func (sc *linkScanner) visible(s string, size int) {
	if s[0] != ' ' {
		// Any visible cell that is not a space ends the chance of the
		// next hyperlink continuing the last one.
		sc.gapClean = false
	}
	if r, _ := utf8.DecodeRuneInString(s[:size]); unicode.IsLetter(r) || unicode.IsDigit(r) {
		sc.gapAlnum = true
	}
	sc.col += ansi.StringWidth(s[:size])
}

// ExtractLinks returns every link in rendered markdown output: each OSC 8
// hyperlink region becomes one entry, with its destination and the cell
// spans of its visible text. Fragments of one link that wrapped across
// lines are grouped in a single entry. Zero-width hyperlink regions are
// skipped. Links whose URL is only an anchor (which glamour renders without
// an OSC 8 sequence) are not reported.
func ExtractLinks(s string) []Link {
	sc := &linkScanner{}
	pos := 0
	for pos < len(s) {
		if s[pos] == '\x1b' {
			seq, next := scanEscape(s, pos)
			if url, ok := parseHyperlink(seq); ok {
				if url == "" {
					sc.closeLink()
				} else {
					sc.openLink(url)
				}
			}
			pos = next
			continue
		}

		if s[pos] == '\n' {
			sc.newline()
			pos++
			continue
		}

		_, size := utf8.DecodeRuneInString(s[pos:])
		if size == 0 {
			size = 1
		}
		sc.visible(s[pos:pos+size], size)
		pos += size
	}
	// Close anything left open at the end of the document.
	for len(sc.stack) > 0 {
		sc.closeLink()
	}

	links := make([]Link, 0, len(sc.links))
	for _, l := range sc.links {
		fragments := make([]LinkFragment, 0, len(l.Fragments))
		for _, f := range l.Fragments {
			if f.End > f.Start {
				fragments = append(fragments, f)
			}
		}
		if len(fragments) == 0 {
			continue
		}
		l.Fragments = fragments
		links = append(links, *l)
	}
	return links
}
