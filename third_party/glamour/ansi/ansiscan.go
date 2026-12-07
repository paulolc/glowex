package ansi

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// scanEscape returns the escape sequence starting at s[i], which must begin
// with ESC, along with the byte position just past it. It recognizes OSC
// (BEL- or ST-terminated), CSI, DCS and the other ST-terminated sequences
// (APC, PM, SOS), and two-byte escapes. An unterminated sequence extends to
// the end of the string.
func scanEscape(s string, i int) (string, int) {
	if i+1 >= len(s) {
		return s[i:], len(s)
	}
	switch c := s[i+1]; c {
	case ']': // OSC: terminated by BEL or ST.
		for j := i + 2; j < len(s); j++ {
			switch s[j] {
			case '\a':
				return s[i : j+1], j + 1
			case '\x1b':
				if j+1 < len(s) && s[j+1] == '\\' {
					return s[i : j+2], j + 2
				}
				// A stray ESC inside an unterminated OSC: stop here.
				return s[i:j], j
			}
		}
		return s[i:], len(s)
	case '[': // CSI: parameter and intermediate bytes, then a final byte.
		j := i + 2
		for j < len(s) && s[j] < 0x40 {
			j++
		}
		if j < len(s) {
			j++
		}
		return s[i:j], j
	case 'P', 'X', '^', '_': // DCS, SOS, PM, APC: terminated by ST.
		for j := i + 2; j+1 < len(s); j++ {
			if s[j] == '\x1b' && s[j+1] == '\\' {
				return s[i : j+2], j + 2
			}
		}
		return s[i:], len(s)
	default: // Two-byte escape (including a bare ST).
		return s[i : i+2], i + 2
	}
}

// isSGR reports whether seq is a CSI Select Graphic Rendition sequence.
func isSGR(seq string) bool {
	return strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m")
}

// isSGRReset reports whether seq resets all graphic rendition attributes.
func isSGRReset(seq string) bool {
	return seq == "\x1b[m" || seq == "\x1b[0m"
}

// parseHyperlink parses an OSC 8 hyperlink sequence, returning the link URL
// and whether the sequence was parsed as a hyperlink at all. An empty URL is
// the hyperlink reset.
func parseHyperlink(seq string) (url string, ok bool) {
	if !strings.HasPrefix(seq, "\x1b]8;") {
		return "", false
	}
	data := strings.TrimSuffix(seq[len("\x1b]8;"):], "\x1b\\")
	data = strings.TrimSuffix(data, "\a")
	// data is "params;url"; params may be empty.
	_, url, found := strings.Cut(data, ";")
	if !found {
		return "", false
	}
	return url, true
}

// A cell records one visible rune of a scanned line: its byte range in the
// line, the cell column it starts at, and the number of cells it occupies.
type cell struct {
	lineStart, lineEnd int
	col, width         int
}

// A lineScan is an ANSI-aware scan of a single rendered line. Visible runes
// are indexed twice: by byte position within the concatenated visible text
// (offsets and sgrs), and by cell column (cells).
type lineScan struct {
	line    string
	visible string
	// offsets has one entry per visible byte, plus a final entry equal to
	// len(line): the byte offset in line of visible byte i.
	offsets []int
	// sgrs has one entry per visible byte, plus a final entry for the end
	// of the line: the SGR sequence active at visible byte i, or "".
	sgrs []string
	// cells holds one entry per visible rune, in order.
	cells []cell
}

// scanLine scans a single rendered line (without a trailing newline).
func scanLine(line string) lineScan {
	ls := lineScan{
		line:    line,
		offsets: make([]int, 0, len(line)),
		sgrs:    make([]string, 0, len(line)/2+1),
		cells:   make([]cell, 0, len(line)),
	}

	var visible strings.Builder
	active := ""
	col := 0
	pos := 0
	for pos < len(line) {
		if line[pos] == '\x1b' {
			seq, next := scanEscape(line, pos)
			if isSGR(seq) {
				if isSGRReset(seq) {
					active = ""
				} else {
					// Syntax highlighting opens with a complete
					// sequence and closes with a reset, so the last
					// non-reset SGR is the active one.
					active = seq
				}
			}
			pos = next
			continue
		}

		_, size := utf8.DecodeRuneInString(line[pos:])
		if size == 0 {
			size = 1
		}
		width := ansi.StringWidth(line[pos : pos+size])
		for k := 0; k < size; k++ {
			visible.WriteByte(line[pos+k])
			ls.offsets = append(ls.offsets, pos+k)
			ls.sgrs = append(ls.sgrs, active)
		}
		ls.cells = append(ls.cells, cell{
			lineStart: pos,
			lineEnd:   pos + size,
			col:       col,
			width:     width,
		})
		col += width
		pos += size
	}
	ls.offsets = append(ls.offsets, len(line))
	ls.sgrs = append(ls.sgrs, active)
	ls.visible = visible.String()
	return ls
}

// sgrAt returns the SGR sequence active at the given position of the visible
// text, or "".
func (ls lineScan) sgrAt(visiblePos int) string {
	if visiblePos < 0 {
		return ""
	}
	if visiblePos >= len(ls.sgrs) {
		visiblePos = len(ls.sgrs) - 1
	}
	return ls.sgrs[visiblePos]
}

// columnsOfRune returns the cell columns at which the given rune occurs.
func (ls lineScan) columnsOfRune(r rune) []int {
	var cols []int
	for _, c := range ls.cells {
		start, size := utf8.DecodeRuneInString(ls.line[c.lineStart:c.lineEnd])
		if size == c.lineEnd-c.lineStart && start == r {
			cols = append(cols, c.col)
		}
	}
	return cols
}

// cellAt returns the cell starting at the given column, if any.
func (ls lineScan) cellAt(col int) (cell, bool) {
	for _, c := range ls.cells {
		if c.col == col {
			return c, true
		}
	}
	return cell{}, false
}

// replaceCells returns the line with the runes starting at the given columns
// replaced by repl, wrapped in prefix and suffix. The escapes surrounding a
// replaced rune (its own styling) are preserved, so the replacement is
// styled exactly like the rune it replaces. Columns without a rune are
// ignored.
func (ls lineScan) replaceCells(cols []int, repl, prefix, suffix string) string {
	replace := make(map[int]struct{}, len(cols))
	for _, c := range cols {
		replace[c] = struct{}{}
	}

	var b strings.Builder
	b.WriteString(prefix)
	pos := 0
	for _, c := range ls.cells {
		if pos < c.lineStart {
			b.WriteString(ls.line[pos:c.lineStart])
		}
		if _, ok := replace[c.col]; ok {
			b.WriteString(repl)
		} else {
			b.WriteString(ls.line[c.lineStart:c.lineEnd])
		}
		pos = c.lineEnd
	}
	if pos < len(ls.line) {
		b.WriteString(ls.line[pos:])
	}
	b.WriteString(suffix)
	return b.String()
}

// visibleWidth returns the number of cells the line occupies.
func (ls lineScan) visibleWidth() int {
	if len(ls.cells) == 0 {
		return 0
	}
	last := ls.cells[len(ls.cells)-1]
	return last.col + last.width
}
