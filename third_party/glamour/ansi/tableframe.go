package ansi

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// Heavy box frame glyphs, following the glowex reference sample
// (box-table-heavy.txt): the outer border and the header separator are heavy,
// the inner column separators and the separators between rows are light, and
// the junctions mix the two accordingly.
const (
	frameHeavyHorizontal         = "━" // ━ U+2501
	frameHeavyVertical           = "┃" // ┃ U+2503
	frameLightHorizontal         = "─" // ─ U+2500
	frameLightVertical           = "│" // │ U+2502
	frameTopLeft                 = "┏" // ┏ U+250F
	frameTopJunction             = "┳" // ┳ U+2533, heavy down
	frameTopRight                = "┓" // ┓ U+2513
	frameHeaderSeparatorLeft     = "┣" // ┣ U+2523
	frameHeaderSeparatorJunction = "╇" // ╇ U+2547, heavy up and sideways, light down
	frameHeaderSeparatorRight    = "┫" // ┫ U+252B
	frameRowSeparatorLeft        = "┠" // ┠ U+2520, heavy vertical, light right
	frameRowSeparatorJunction    = "┼" // ┼ U+253C
	frameRowSeparatorRight       = "┨" // ┨ U+2528
	frameBottomLeft              = "┗" // ┗ U+2517
	frameBottomJunction          = "┷" // ┷ U+2537, light up, heavy sideways
	frameBottomRight             = "┛" // ┛ U+251B

	// Scaffold marker glyphs for the lipgloss render in frame mode:
	// private-use characters that content never contains, identifying
	// the separator lines lipgloss renders between the rows.
	frameMarkerHeaderSeparator = "\uE001" // header separator cells
	frameMarkerRowSeparator    = "\uE002" // row separator cells
	frameMarkerJunction        = "\uE003" // separator line junctions
)

// frameScaffoldBorder is the border used for the lipgloss render when the
// heavy box frame is on. Its glyphs are scaffolding, never seen as such in
// the output: the frame is drawn around the rendered cell grid, replacing
// every separator position, so the glyphs only need to be distinct, one
// cell wide, and unrecognizable as content. The private-use markers make
// the separator lines identifiable even between the wrapped lines of one
// row; the left and right glyphs are the final light inner separators.
func frameScaffoldBorder() lipgloss.Border {
	return lipgloss.Border{
		Top:    frameMarkerHeaderSeparator,
		Bottom: frameMarkerRowSeparator,
		Left:   frameLightVertical,
		Right:  frameLightVertical,
		Middle: frameMarkerJunction,
	}
}

// frameTable wraps the rendered table s in the heavy box frame. hasHeader
// reports whether the table has a header row. Column widths, cell padding
// and alignment are exactly the ones lipgloss computed for s; only the
// frame is added. It returns s unchanged when its structure is not
// recognized.
func (e *TableElement) frameTable(ctx RenderContext, s string, hasHeader bool) string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")

	// Identify the separator lines by their private-use marker glyphs:
	// the header separator (rendered from the border's Top glyph) and the
	// row separators (rendered from the border's Bottom glyph).
	headerSep := -1
	rowSeps := make(map[int]struct{})
	for i, line := range lines {
		switch {
		case scanLine(line).isOnlyGlyphs(firstRune(frameMarkerHeaderSeparator), firstRune(frameMarkerJunction)):
			headerSep = i
		case scanLine(line).isOnlyGlyphs(firstRune(frameMarkerRowSeparator), firstRune(frameMarkerJunction)):
			rowSeps[i] = struct{}{}
		}
	}

	// Measure the column boundaries from the header separator line, whose
	// junction columns are exactly the columns of the inner column
	// separators.
	measureLine := headerSep
	if measureLine < 0 {
		for i := range lines {
			if _, ok := rowSeps[i]; ok {
				measureLine = i
				break
			}
		}
	}
	if measureLine < 0 {
		if len(lines) == 0 {
			return s
		}
		measureLine = 0
	}
	measure := scanLine(lines[measureLine])

	junctions := measure.columnsOfRune(firstRune(frameMarkerJunction))
	if len(junctions) == 0 && headerSep >= 0 {
		junctions = measure.columnsOfRune(firstRune(frameLightVertical))
	}
	widths, ok := junctionsToWidths(junctions, measure.visibleWidth())
	if !ok {
		return s
	}

	styled := e.frameGlyphStyle(ctx)

	var out []string
	out = append(out, frameBorderLine(widths, frameTopLeft, frameHeavyHorizontal, frameTopJunction, frameTopRight, styled))

	for i, line := range lines {
		_, isRowSep := rowSeps[i]
		switch {
		case i == headerSep:
			out = append(out, frameBorderLine(widths, frameHeaderSeparatorLeft, frameHeavyHorizontal,
				frameHeaderSeparatorJunction, frameHeaderSeparatorRight, styled))
		case isRowSep:
			out = append(out, frameBorderLine(widths, frameRowSeparatorLeft, frameLightHorizontal,
				frameRowSeparatorJunction, frameRowSeparatorRight, styled))
		case hasHeader && (headerSep < 0 || i < headerSep):
			// A header row: its inner column separators join the
			// heavy frame. The replacement rune keeps the styling
			// escapes of the rune it replaces.
			ls := scanLine(line)
			out = append(out, ls.replaceCells(junctions, frameHeavyVertical,
				styled(frameHeavyVertical), styled(frameHeavyVertical)))
		default:
			// Body rows keep their light inner column separators;
			// the heavy outer border is added around them.
			out = append(out, styled(frameHeavyVertical)+line+styled(frameHeavyVertical))
		}
	}

	out = append(out, frameBorderLine(widths, frameBottomLeft, frameHeavyHorizontal, frameBottomJunction, frameBottomRight, styled))
	return strings.Join(out, "\n")
}

// junctionsToWidths derives the column widths from the separator line's
// junction columns and total width. Each junction column is one cell wide,
// so the column between junctions k-1 and k spans junctions[k-1]+1 to
// junctions[k]-1.
func junctionsToWidths(junctions []int, lineWidth int) ([]int, bool) {
	if len(junctions) == 0 {
		// A single-column table has no junctions.
		if lineWidth < 0 {
			return nil, false
		}
		return []int{lineWidth}, true
	}
	widths := make([]int, 0, len(junctions)+1)
	prev := -1
	for _, j := range junctions {
		if j <= prev {
			return nil, false
		}
		widths = append(widths, j-prev-1)
		prev = j
	}
	if last := lineWidth - prev - 1; last >= 0 {
		widths = append(widths, last)
	} else {
		return nil, false
	}
	return widths, true
}

// frameBorderLine builds one horizontal frame line: left, one cell glyph run
// per column with junctions between them, right.
func frameBorderLine(widths []int, left, cell, junction, right string, styled func(string) string) string {
	var b strings.Builder
	b.WriteString(styled(left))
	for i, w := range widths {
		if w > 0 {
			b.WriteString(styled(strings.Repeat(cell, w)))
		}
		if i < len(widths)-1 {
			b.WriteString(styled(junction))
		}
	}
	b.WriteString(styled(right))
	return b.String()
}

// frameGlyphStyle returns how frame glyphs are styled: like the table's
// border, i.e. with the document's background color when the style defines
// one.
func (e *TableElement) frameGlyphStyle(ctx RenderContext) func(string) string {
	docRules := ctx.options.Styles.Document
	if docRules.BackgroundColor == nil {
		return func(s string) string { return s }
	}
	color := *docRules.BackgroundColor
	return func(s string) string {
		return styleText(StylePrimitive{BackgroundColor: &color}, s)
	}
}

// firstRune returns the first rune of s.
func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// isOnlyGlyphs reports whether every visible cell of the scanned line holds
// one of the given runes.
func (ls lineScan) isOnlyGlyphs(rs ...rune) bool {
	if len(ls.cells) == 0 {
		return false
	}
	for _, c := range ls.cells {
		start, size := utf8.DecodeRuneInString(ls.line[c.lineStart:c.lineEnd])
		if size != c.lineEnd-c.lineStart {
			return false
		}
		found := false
		for _, r := range rs {
			if start == r {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
