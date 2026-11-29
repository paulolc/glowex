package ui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"charm.land/glamour/v2"
	runewidth "github.com/mattn/go-runewidth"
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
	// cstart and cend are the fragment's cell (display-width) columns
	// within its line, for mouse hit-testing.
	cstart, cend int
}

// docLink is a link in the rendered document, ready for the pager.
type docLink struct {
	text string
	dest string // as authored
	kind linkKind
	frags []spanFrag
	// line and col give the position of the link's first fragment
	// (rendered line, plain-text column) for positional navigation.
	line, col int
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

// --- segmented rendering (design F3) ---
//
// Glamour applies its word wrap to code blocks too, which destroys
// preformatted content (diagrams) at the column width. glowex renders
// prose segments at the column width and fenced code segments with
// wrapping disabled, so code lines keep their natural width; the pager
// clips them at the terminal edge instead — never wrapped, never
// clipped at the column.

type sourceSegment struct {
	code bool
	text string
}

// splitCodeSegments splits markdown into alternating prose and fenced
// code segments. Fence lines belong to the code segment.
func splitCodeSegments(markdown string) []sourceSegment {
	lines := strings.Split(markdown, "\n")
	var segs []sourceSegment
	var cur []string
	curCode := false
	inFence := false
	var fenceMark byte
	flush := func() {
		if len(cur) > 0 {
			segs = append(segs, sourceSegment{code: curCode, text: strings.Join(cur, "\n")})
			cur = nil
		}
	}
	for _, ln := range lines {
		trimmed := strings.TrimLeft(ln, " ")
		indent := len(ln) - len(trimmed)
		fence := indent <= 3 && len(trimmed) >= 3 &&
			(strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"))
		switch {
		case fence && !inFence:
			if !curCode {
				flush()
				curCode = true
			}
			inFence = true
			fenceMark = trimmed[0]
			cur = append(cur, ln)
		case fence && inFence && trimmed[0] == fenceMark:
			inFence = false
			cur = append(cur, ln)
			flush()
			curCode = false
		default:
			cur = append(cur, ln)
		}
	}
	flush()
	return segs
}

var refDefRe = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:`)

// referenceDefinitions collects the document's link reference
// definitions so prose fragments rendered separately still resolve
// their references.
func referenceDefinitions(markdown string) string {
	var defs []string
	for _, ln := range strings.Split(markdown, "\n") {
		if refDefRe.MatchString(ln) {
			defs = append(defs, ln)
		}
	}
	return strings.Join(defs, "\n")
}

// trimBlankLines drops leading and trailing lines with no printable
// text from a rendered fragment.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	lo := 0
	for lo < len(lines) && strings.TrimSpace(buildPlainMap(lines[lo]).plain) == "" {
		lo++
	}
	hi := len(lines)
	for hi > lo && strings.TrimSpace(buildPlainMap(lines[hi-1]).plain) == "" {
		hi--
	}
	return strings.Join(lines[lo:hi], "\n")
}

// renderWithCodeSegments renders markdown segment by segment using
// renderers from newRenderer (parameterised by wrap width) and joins
// the fragments with the single blank line glamour puts between
// blocks. Without fenced code blocks it is a single render, exactly
// as upstream.
func renderWithCodeSegments(newRenderer func(int) (*glamour.TermRenderer, error), markdown string, width int) (string, error) {
	segs := splitCodeSegments(markdown)
	hasCode := false
	for _, s := range segs {
		if s.code {
			hasCode = true
		}
	}
	if !hasCode {
		r, err := newRenderer(width)
		if err != nil {
			return "", fmt.Errorf("error creating glamour renderer: %w", err)
		}
		out, err := r.Render(markdown)
		if err != nil {
			return "", fmt.Errorf("error rendering markdown: %w", err)
		}
		return out, nil
	}
	refs := referenceDefinitions(markdown)
	var parts []string
	for _, seg := range segs {
		wrap := width
		body := seg.text
		if seg.code {
			wrap = 0
		} else if refs != "" {
			body += "\n\n" + refs
		}
		r, err := newRenderer(wrap)
		if err != nil {
			return "", fmt.Errorf("error creating glamour renderer: %w", err)
		}
		out, err := r.Render(body)
		if err != nil {
			return "", fmt.Errorf("error rendering markdown: %w", err)
		}
		if trimmed := trimBlankLines(out); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return "\n" + strings.Join(parts, "\n\n") + "\n", nil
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

	// Pass 2: locate every link's span in the final content. Explicit
	// links are located first: they are reliable anchors. An implicit
	// link is then searched only in the gap between the explicit spans
	// surrounding it in source order, so an implicit occurrence that
	// cannot be located in its own region (e.g. clipped away at the
	// terminal edge) never falls through and consumes a later explicit
	// link's text.
	pm = buildPlainMap(cleaned)
	out := linkBuild{content: cleaned, anchors: map[string]int{}}
	spans := make([][2]int, len(links))
	located := make([]bool, len(links))
	cursor = 0
	for i, l := range links {
		if l.implicit || l.text == "" {
			continue
		}
		start, end, ok := findMatch(pm.plain, cursor, l.text)
		if !ok {
			continue
		}
		cursor = end
		spans[i] = [2]int{start, end}
		located[i] = true
	}
	// nextBound[i] = start of the next located explicit span after i.
	nextBound := make([]int, len(links))
	bound := len(pm.plain)
	for i := len(links) - 1; i >= 0; i-- {
		nextBound[i] = bound
		if located[i] && !links[i].implicit {
			bound = spans[i][0]
		}
	}
	cursor = 0
	for i, l := range links {
		if located[i] || l.text == "" {
			continue
		}
		start, end, ok := findMatch(pm.plain, cursor, l.text)
		if !ok || start >= nextBound[i] {
			continue
		}
		cursor = end
		spans[i] = [2]int{start, end}
		located[i] = true
	}
	for i, l := range links {
		if !located[i] {
			continue
		}
		frags := fragsFor(pm, spans[i][0], spans[i][1])
		line, col := 0, 0
		if len(frags) > 0 {
			line, col = frags[0].line, frags[0].cstart
		}
		out.links = append(out.links, docLink{
			text:  l.text,
			dest:  l.dest,
			kind:  classifyDest(l.dest),
			frags: frags,
			line:  line,
			col:   col,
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
// whitespace followed by the destination suffix glamour appended. The
// suffix's rendered form depends on the destination: verbatim for most,
// but a destination containing spaces is rendered URL-escaped and
// root-prefixed ("/bible-books/Books%20of%20the%20Bible/Genesis.md").
// The suffix may also be split by wrapping at any point. All candidate
// forms are tried with a whitespace-tolerant match.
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
	for _, cand := range suffixCandidates(dest) {
		if end, ok := matchSuffixForm(plain, i, cand); ok {
			return end, true
		}
	}
	return 0, false
}

// suffixCandidates lists the forms glamour may render a link
// destination in when appending it after the link text.
func suffixCandidates(dest string) []string {
	cands := []string{dest}
	if !strings.Contains(dest, "://") && !strings.HasPrefix(dest, "/") && !strings.HasPrefix(dest, "#") {
		if esc := strings.ReplaceAll(dest, " ", "%20"); esc != dest {
			cands = append(cands, esc, "/"+esc)
		}
	}
	return cands
}

// matchSuffixForm matches cand at plain[i:]. A space in the candidate
// matches any whitespace run (a wrap). Before any other character, a
// whitespace run containing a newline may be skipped (a wrapped
// suffix is split by a line break plus indentation, possibly mid-word
// after a hyphen); a run of plain spaces alone ends the match.
func matchSuffixForm(plain string, i int, cand string) (int, bool) {
	j := 0
	for j < len(cand) {
		if cand[j] == ' ' {
			if i >= len(plain) || !isSpaceByte(plain[i]) {
				return 0, false
			}
			for i < len(plain) && isSpaceByte(plain[i]) {
				i++
			}
			j++
			continue
		}
		if i < len(plain) && isSpaceByte(plain[i]) {
			k := i
			hasNL := false
			for k < len(plain) && isSpaceByte(plain[k]) {
				if plain[k] == '\n' {
					hasNL = true
				}
				k++
			}
			if hasNL {
				i = k
			}
		}
		if i >= len(plain) || plain[i] != cand[j] {
			return 0, false
		}
		i++
		j++
	}
	return i, true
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
			ls := pos
			for ls > 0 && pm.plain[ls-1] != '\n' {
				ls--
			}
			frags = append(frags, spanFrag{
				line:   line,
				start:  pm.rawOfPlain[pos],
				end:    pm.rawOfPlain[fragEnd],
				cstart: runewidth.StringWidth(pm.plain[ls:pos]),
				cend:   runewidth.StringWidth(pm.plain[ls:fragEnd]),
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

// fragStyle pairs a fragment with the SGR sequences wrapping it.
type fragStyle struct {
	frag    spanFrag
	on, off string
}

// applyFragStyles wraps each styled fragment in its on/off sequences.
// Resets inside a fragment re-assert the sequences so the styling
// survives glamour's own. Fragment offsets are byte offsets into the
// whole content string.
func applyFragStyles(content string, styled []fragStyle) string {
	if len(styled) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	lineStart := make([]int, len(lines))
	off := 0
	for i, ln := range lines {
		lineStart[i] = off
		off += len(ln) + 1
	}
	byLine := map[int][]fragStyle{}
	for _, fs := range styled {
		byLine[fs.frag.line] = append(byLine[fs.frag.line], fs)
	}
	for ln, frags := range byLine {
		if ln < 0 || ln >= len(lines) {
			continue
		}
		line := lines[ln]
		base := lineStart[ln]
		// Apply right to left so earlier offsets stay valid.
		sort.Slice(frags, func(a, b int) bool { return frags[a].frag.start > frags[b].frag.start })
		for _, fs := range frags {
			s, e := fs.frag.start-base, fs.frag.end-base
			if s < 0 || e > len(line) || s >= e {
				continue
			}
			frag := strings.ReplaceAll(line[s:e], "\x1b[0m", "\x1b[0m"+fs.on)
			line = line[:s] + fs.on + frag + fs.off + line[e:]
		}
		lines[ln] = line
	}
	return strings.Join(lines, "\n")
}

// highlightLink returns content with the link's fragments wrapped in
// reverse video.
func highlightLink(content string, link docLink) string {
	styled := make([]fragStyle, 0, len(link.frags))
	for _, f := range link.frags {
		styled = append(styled, fragStyle{f, revVideoOn, revVideoOff})
	}
	return applyFragStyles(content, styled)
}

// styleLinks returns content with every link's fragments underlined
// (the affordance that identifies a link at rest) and the selected
// link, if any, additionally wrapped in reverse video. The underline
// is deliberately NOT coloured: the SGR 58 underline-colour sequence
// (58;5;<n>) is misparsed by terminals without support for it — the
// parameter 5 is applied on its own, which is the blink attribute, and
// the links flash. A plain underline takes the link text's colour.
func styleLinks(content string, links []docLink, sel int) string {
	ulOn := "\x1b[4m"
	ulOff := "\x1b[24m"
	styled := make([]fragStyle, 0, len(links))
	for i, l := range links {
		on, off := ulOn, ulOff
		if i == sel {
			on = revVideoOn + ulOn
			off = ulOff + revVideoOff
		}
		for _, f := range l.frags {
			styled = append(styled, fragStyle{f, on, off})
		}
	}
	return applyFragStyles(content, styled)
}
