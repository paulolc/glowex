package ansi

import (
	"bytes"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	astext "github.com/yuin/goldmark/extension/ast"
)

// A TableElement is used to render tables.
type TableElement struct {
	lipgloss *table.Table
	table    *astext.Table
	header   []string
	row      []string
	source   []byte

	tableImages []tableLink
	tableLinks  []tableLink

	// SectionIndent indents the table by the section indentation option;
	// it is zero for tables nested inside other blocks, which the
	// enclosing block already indents.
	SectionIndent int

	// hasHeader records whether a header row was rendered, so the frame
	// option can tell header lines from body lines.
	hasHeader bool
}

// A TableRowElement is used to render a single row in a table.
type TableRowElement struct{}

// A TableHeadElement is used to render a table's head element.
type TableHeadElement struct{}

// A TableCellElement is used to render a single cell in a row.
type TableCellElement struct {
	Children []ElementRenderer
	Head     bool
}

// Render renders a TableElement.
func (e *TableElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	var indentation uint
	var margin uint
	rules := ctx.options.Styles.Table
	if rules.Indent != nil {
		indentation = *rules.Indent
	}
	if rules.Margin != nil {
		margin = *rules.Margin
	}

	iw := NewIndentWriter(w, int(indentation+margin)+e.SectionIndent, func(_ io.Writer) {
		_, _ = renderText(w, bs.Current().Style.StylePrimitive, " ")
	})
	defer iw.Close() //nolint:errcheck

	style := bs.With(rules.StylePrimitive)

	_, _ = renderText(iw, bs.Current().Style.StylePrimitive, rules.BlockPrefix)
	_, _ = renderText(iw, style, rules.Prefix)
	width := int(ctx.blockStack.Width(ctx)) - e.SectionIndent

	wrap := true
	if ctx.options.TableWrap != nil {
		wrap = *ctx.options.TableWrap
	}
	// The heavy box frame adds two columns of outer border around the
	// table, so the cell grid renders two columns narrower and the framed
	// table fits its block exactly, as the unframed one does.
	if ctx.options.TableFrame == TableFrameHeavyBox {
		width = max(width-2, 0)
	}
	ctx.table.lipgloss = table.New().Width(width).Wrap(wrap)

	if err := e.collectLinksAndImages(ctx); err != nil {
		return err
	}

	return nil
}

func (e *TableElement) setStyles(ctx RenderContext) {
	docRules := ctx.options.Styles.Document
	if docRules.BackgroundColor != nil {
		baseStyle := lipgloss.NewStyle().Background(lipgloss.Color(*docRules.BackgroundColor))
		ctx.table.lipgloss.BaseStyle(baseStyle)
	}

	ctx.table.lipgloss = ctx.table.lipgloss.StyleFunc(func(_, col int) lipgloss.Style {
		st := lipgloss.NewStyle().Inline(false)
		// Default Styles
		st = st.Margin(0, 1)

		// Override with custom styles
		if m := ctx.options.Styles.Table.Margin; m != nil {
			st = st.Padding(0, int(*m))
		}
		switch e.table.Alignments[col] {
		case astext.AlignLeft:
			st = st.Align(lipgloss.Left).PaddingRight(0)
		case astext.AlignCenter:
			st = st.Align(lipgloss.Center)
		case astext.AlignRight:
			st = st.Align(lipgloss.Right).PaddingLeft(0)
		case astext.AlignNone:
			// do nothing
		}

		return st
	})
}

func (e *TableElement) setBorders(ctx RenderContext) {
	rules := ctx.options.Styles.Table

	if ctx.options.TableFrame == TableFrameHeavyBox {
		// The frame replaces every separator with its own glyphs, so
		// the lipgloss border is just scaffolding: fixed, distinct,
		// one-cell glyphs. The style's separator characters are
		// ignored in this mode. Row separators are rendered so the
		// frame can tell where each row starts, which the wrapped
		// lines of a tall cell would otherwise hide.
		ctx.table.lipgloss.Border(frameScaffoldBorder())
		ctx.table.lipgloss.BorderRow(true)
	} else {
		border := lipgloss.NormalBorder()
		if rules.RowSeparator != nil && rules.ColumnSeparator != nil {
			border = lipgloss.Border{
				Top:    *rules.RowSeparator,
				Bottom: *rules.RowSeparator,
				Left:   *rules.ColumnSeparator,
				Right:  *rules.ColumnSeparator,
				Middle: *rules.CenterSeparator,
			}
		}
		ctx.table.lipgloss.Border(border)
	}
	ctx.table.lipgloss.BorderTop(false)
	ctx.table.lipgloss.BorderLeft(false)
	ctx.table.lipgloss.BorderRight(false)
	ctx.table.lipgloss.BorderBottom(false)
}

// Finish finishes rendering a TableElement.
func (e *TableElement) Finish(_ io.Writer, ctx RenderContext) error {
	defer func() {
		ctx.table.lipgloss = nil
		ctx.table.tableImages = nil
		ctx.table.tableLinks = nil
		ctx.table.hasHeader = false
	}()

	rules := ctx.options.Styles.Table

	e.setStyles(ctx)
	e.setBorders(ctx)

	out := ctx.table.lipgloss.String()
	if ctx.options.TableFrame == TableFrameHeavyBox {
		out = e.frameTable(ctx, out, ctx.table.hasHeader)
	}

	ow := ctx.blockStack.Current().Block
	outw := io.Writer(ow)
	var iw *IndentWriter
	if e.SectionIndent > 0 {
		// The lipgloss table (and the frame around it) is written
		// straight into the enclosing block, so the section indent
		// that Render applied to the table's prefix would never reach
		// its rows. Indent the whole table here: the framed table's
		// left border must line up with the surrounding paragraph
		// text, not stick out of the section's body column.
		iw = NewIndentWriter(ow, e.SectionIndent, nil)
		// Render may already have written a non-empty table prefix on
		// this line; then the first output line is a continuation, not
		// a new line to indent.
		iw.skipIndent = !atLineStart(ow)
		outw = iw
	}

	if _, err := io.WriteString(outw, out); err != nil {
		return fmt.Errorf("glamour: error writing to buffer: %w", err)
	}

	_, _ = renderText(outw, ctx.blockStack.With(rules.StylePrimitive), rules.Suffix)
	_, _ = renderText(outw, ctx.blockStack.Current().Style.StylePrimitive, rules.BlockSuffix)

	e.printTableLinks(ctx, outw)

	if iw != nil {
		if err := iw.Close(); err != nil {
			return fmt.Errorf("glamour: error closing indent writer: %w", err)
		}
	}

	ctx.table.lipgloss = nil
	return nil
}

// atLineStart reports whether the buffer is empty or ends at a line
// boundary.
func atLineStart(b *bytes.Buffer) bool {
	bs := b.Bytes()
	return len(bs) == 0 || bs[len(bs)-1] == '\n'
}

// Finish finishes rendering a TableRowElement.
func (e *TableRowElement) Finish(_ io.Writer, ctx RenderContext) error {
	if ctx.table.lipgloss == nil {
		return nil
	}

	ctx.table.lipgloss.Row(ctx.table.row...)
	ctx.table.row = []string{}
	return nil
}

// Finish finishes rendering a TableHeadElement.
func (e *TableHeadElement) Finish(_ io.Writer, ctx RenderContext) error {
	if ctx.table.lipgloss == nil {
		return nil
	}

	ctx.table.hasHeader = len(ctx.table.header) > 0
	ctx.table.lipgloss.Headers(ctx.table.header...)
	ctx.table.header = []string{}
	return nil
}

// Render renders a TableCellElement.
func (e *TableCellElement) Render(_ io.Writer, ctx RenderContext) error {
	var b bytes.Buffer
	style := ctx.options.Styles.Table.StylePrimitive
	for _, child := range e.Children {
		if r, ok := child.(StyleOverriderElementRenderer); ok {
			if err := r.StyleOverrideRender(&b, ctx, style); err != nil {
				return fmt.Errorf("glamour: error rendering with style: %w", err)
			}
		} else {
			var bb bytes.Buffer
			if err := child.Render(&bb, ctx); err != nil {
				return fmt.Errorf("glamour: error rendering: %w", err)
			}
			el := &BaseElement{
				Token: bb.String(),
				Style: style,
			}
			if err := el.Render(&b, ctx); err != nil {
				return err
			}
		}
	}

	if e.Head {
		ctx.table.header = append(ctx.table.header, b.String())
	} else {
		ctx.table.row = append(ctx.table.row, b.String())
	}

	return nil
}
