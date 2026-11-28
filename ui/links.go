package ui

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// This file locates link spans in glamour's rendered output (ADR 0001:
// post-processing, not a glamour fork) and produces the pager's final
// content: appended destinations stripped, centred-column margin applied,
// every link's span recorded for walking and highlighting.

// markdownParser matches the parser family glamour itself uses, so the
// links and headings extracted here line up with what glamour renders.
func markdownParser() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extension.GFM))
}

func textReader(src []byte) text.Reader {
	return text.NewReader(src)
}

type linkKind int

const (
	kindFile linkKind = iota
	kindAnchor
	kindExternal
)

func classifyDest(dest string) linkKind {
	if strings.HasPrefix(dest, "#") {
		return kindAnchor
	}
	if schemeRe.MatchString(dest) {
		return kindExternal
	}
	return kindFile
}

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// spanFrag is one line's worth of a link's rendered span: byte offsets
// within that rendered line.
type spanFrag struct {
	line       int
	start, end int
}

// docLink is a link in the rendered document, ready for the pager.
type docLink struct {
	text string
	dest string // as authored
	kind linkKind
	frags []spanFrag
}

// firstLine returns the first rendered line the link touches, or -1.
func (l docLink) firstLine() int {
	if len(l.frags) == 0 {
		return -1
	}
	return l.frags[0].line
}

// lastLine returns the last rendered line the link touches, or -1.
func (l docLink) lastLine() int {
	if len(l.frags) == 0 {
		return -1
	}
	return l.frags[len(l.frags)-1].line
}

// visibleIn reports whether any fragment lies within [top, bottom).
func (l docLink) visibleIn(top, bottom int) bool {
	for _, f := range l.frags {
		if f.line >= top && f.line < bottom {
			return true
		}
	}
	return false
}

// plainMap maps between a rendered string and its plain text (ANSI escape
// sequences removed). rawOfPlain[i] is the raw byte offset corresponding
// to plain byte offset i; lineOfPlain[i] is the rendered line containing
// plain byte offset i.
type plainMap struct {
	plain      string
	rawOfPlain []int
	lineOfPlain []int
}

func buildPlainMap(s string) plainMap {
	var b strings.Builder
	b.Grow(len(s))
	rawOf := make([]int, 0, len(s)+1)
	lineOf := make([]int, 0, len(s)+1)
	line := 0
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
			// Skip an escape sequence.
			j := skipEscape(s, i)
			if j > i {
				i = j
				continue
			}
		}
		rawOf = append(rawOf, i)
		lineOf = append(lineOf, line)
		b.WriteByte(s[i])
		if s[i] == '\n' {
			line++
		}
		i++
	}
	rawOf = append(rawOf, len(s))
	lineOf = append(lineOf, line)
	return plainMap{plain: b.String(), rawOfPlain: rawOf, lineOfPlain: lineOf}
}

// skipEscape returns the offset just past the escape sequence starting at
// s[i] (which is ESC), or i if it is not a recognised sequence.
func skipEscape(s string, i int) int {
	if i+1 >= len(s) {
		return i
	}
	switch s[i+1] {
	case '[': // CSI: parameters/intermediates, then a final byte 0x40-0x7E
		j := i + 2
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
			j++
		}
		if j < len(s) {
			return j + 1
		}
		return len(s)
	case ']': // OSC: terminated by BEL or ESC backslash
		j := i + 2
		for j < len(s) {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
			j++
		}
		return len(s)
	default: // two-byte sequence
		return i + 2
	}
}

// linkBuild is the result of processing one rendered document.
type linkBuild struct {
	content string
	links   []docLink
	anchors map[string]int // slug -> rendered line
}

// buildLinkedContent takes glamour's rendered output plus the source
// links in document order and produces the pager's content: appended
// destinations removed, each line prefixed with margin spaces, link spans
// located. Links whose text cannot be found in the output are dropped.
func buildLinkedContent(rendered string, links []srcLink, headings []headingInfo, margin int) linkBuild {
	// Pass 1: find the " destination" suffix glamour appended after each
	// explicit link's text, as raw byte ranges to delete.
	pm := buildPlainMap(rendered)
	var strip [][2]int
	cursor := 0
	for _, l := range links {
		if l.implicit || l.text == "" {
			continue
		}
		_, textEnd, ok := findMatch(pm.plain, cursor, l.text)
		if !ok {
			continue
		}
		if classifyDest(l.dest) != kindAnchor {
			if end, ok := matchSuffix(pm.plain, textEnd, l.dest); ok {
				strip = append(strip, [2]int{pm.rawOfPlain[textEnd], pm.rawOfPlain[end]})
				cursor = end
				continue
			}
		}
		cursor = textEnd
	}
	cleaned := deleteRanges(rendered, strip)

	// Apply the centred-column margin.
	if margin > 0 {
		prefix := strings.Repeat(" ", margin)
		lines := strings.Split(cleaned, "\n")
		for i := range lines {
			lines[i] = prefix + lines[i]
		}
		cleaned = strings.Join(lines, "\n")
	}

	// Pass 2: locate every link's span in the final content.
	pm = buildPlainMap(cleaned)
	out := linkBuild{content: cleaned, anchors: map[string]int{}}
	cursor = 0
	for _, l := range links {
		if l.text == "" {
			continue
		}
		start, end, ok := findMatch(pm.plain, cursor, l.text)
		if !ok {
			continue
		}
		cursor = end
		out.links = append(out.links, docLink{
			text:  l.text,
			dest:  l.dest,
			kind:  classifyDest(l.dest),
			frags: fragsFor(pm, start, end),
		})
	}

	// Locate anchor targets: heading texts, in document order.
	hcursor := 0
	for _, h := range headings {
		if h.text == "" {
			continue
		}
		pos, end, ok := findMatch(pm.plain, hcursor, h.text)
		if !ok {
			continue
		}
		hcursor = end
		out.anchors[h.slug] = pm.lineOfPlain[pos]
	}
	return out
}

// findMatch finds needle in plain starting at or after `from`, tolerating
// wrapping: a space in the needle matches any run of whitespace in the
// text (a wrap replaces the space with a line break plus indentation).
// It returns the plain offsets of the match.
func findMatch(plain string, from int, needle string) (int, int, bool) {
	needle = strings.Join(strings.Fields(needle), " ")
	if needle == "" || from > len(plain) {
		return 0, 0, false
	}
	for start := from; start < len(plain); {
		idx := strings.IndexByte(plain[start:], needle[0])
		if idx < 0 {
			return 0, 0, false
		}
		s := start + idx
		if end, ok := matchAt(plain, s, needle); ok {
			return s, end, true
		}
		start = s + 1
	}
	return 0, 0, false
}

func matchAt(plain string, s int, needle string) (int, bool) {
	i, j := s, 0
	for j < len(needle) {
		if needle[j] == ' ' {
			if i >= len(plain) || !isSpaceByte(plain[i]) {
				return 0, false
			}
			for i < len(plain) && isSpaceByte(plain[i]) {
				i++
			}
			j++
			continue
		}
		if i >= len(plain) || plain[i] != needle[j] {
			return 0, false
		}
		i++
		j++
	}
	return i, true
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// matchSuffix reports whether the plain text at pos continues with
// whitespace followed by dest (the suffix glamour appended). A single
// line break plus indentation is tolerated (a wrap between text and
// destination); a destination itself split by wrapping does not match.
func matchSuffix(plain string, pos int, dest string) (int, bool) {
	i := pos
	for i < len(plain) && (plain[i] == ' ' || plain[i] == '\t') {
		i++
	}
	if i < len(plain) && plain[i] == '\n' {
		i++
		for i < len(plain) && (plain[i] == ' ' || plain[i] == '\t') {
			i++
		}
	}
	if i == pos {
		return 0, false
	}
	if strings.HasPrefix(plain[i:], dest) {
		return i + len(dest), true
	}
	return 0, false
}

// deleteRanges removes the given sorted raw byte ranges from s.
func deleteRanges(s string, ranges [][2]int) string {
	if len(ranges) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	cur := 0
	for _, r := range ranges {
		if r[0] < cur {
			continue
		}
		b.WriteString(s[cur:r[0]])
		cur = r[1]
	}
	b.WriteString(s[cur:])
	return b.String()
}

// fragsFor converts a plain byte range into per-line raw fragments.
func fragsFor(pm plainMap, start, end int) []spanFrag {
	var frags []spanFrag
	pos := start
	for pos < end {
		line := pm.lineOfPlain[pos]
		// Advance to the end of this line's portion of the range.
		next := pos
		for next < end && pm.lineOfPlain[next] == line {
			next++
		}
		// A trailing newline belongs to no fragment.
		fragEnd := next
		if fragEnd > pos && pm.plain[fragEnd-1] == '\n' {
			fragEnd--
		}
		// Whitespace at a fragment's edges is wrap indentation, not
		// link text.
		for pos < fragEnd && (pm.plain[pos] == ' ' || pm.plain[pos] == '\t') {
			pos++
		}
		for fragEnd > pos && (pm.plain[fragEnd-1] == ' ' || pm.plain[fragEnd-1] == '\t') {
			fragEnd--
		}
		if fragEnd > pos {
			frags = append(frags, spanFrag{
				line:  line,
				start: pm.rawOfPlain[pos],
				end:   pm.rawOfPlain[fragEnd],
			})
		}
		pos = next
	}
	return frags
}

const (
	revVideoOn  = "\x1b[7m"
	revVideoOff = "\x1b[27m"
)

// highlightLink returns content with the link's fragments wrapped in
// reverse video. Resets inside a fragment re-assert reverse video so the
// highlight survives glamour's own styling. Fragment offsets are byte
// offsets into the whole content string.
func highlightLink(content string, link docLink) string {
	if len(link.frags) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	lineStart := make([]int, len(lines))
	off := 0
	for i, ln := range lines {
		lineStart[i] = off
		off += len(ln) + 1
	}
	byLine := map[int][]spanFrag{}
	for _, f := range link.frags {
		byLine[f.line] = append(byLine[f.line], f)
	}
	for ln, frags := range byLine {
		if ln < 0 || ln >= len(lines) {
			continue
		}
		line := lines[ln]
		base := lineStart[ln]
		// Apply right to left so earlier offsets stay valid.
		for i := len(frags) - 1; i >= 0; i-- {
			f := frags[i]
			s, e := f.start-base, f.end-base
			if s < 0 || e > len(line) || s >= e {
				continue
			}
			frag := strings.ReplaceAll(line[s:e], "\x1b[0m", "\x1b[0m"+revVideoOn)
			line = line[:s] + revVideoOn + frag + revVideoOff + line[e:]
		}
		lines[ln] = line
	}
	return strings.Join(lines, "\n")
}
