package ansi

import (
	"bytes"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
)

// BlockElement provides a render buffer for children of a block element.
// After all children have been rendered into it, it applies indentation and
// margins around them and writes everything to the parent rendering buffer.
type BlockElement struct {
	Block   *bytes.Buffer
	Style   StyleBlock
	Margin  bool
	Newline bool

	// SectionIndent is the section indentation of the block, in spaces.
	// It is kept apart from the style's indent because that indent is a
	// count of indent tokens (a blockquote's bar, for instance): folding
	// the section indent into it would repeat the token once per section
	// column instead of indenting with spaces.
	SectionIndent int
}

// Render renders a BlockElement.
func (e *BlockElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	bs.Push(*e)

	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, e.Style.BlockPrefix)
	_, _ = renderText(bs.Current().Block, bs.Current().Style.StylePrimitive, e.Style.Prefix)
	return nil
}

// Finish finishes rendering a BlockElement.
func (e *BlockElement) Finish(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	if e.Margin { //nolint: nestif
		s := lipgloss.Wrap(
			bs.Current().Block.String(),
			int(bs.Width(ctx)),
			" ,.;-+|",
		)

		// The section indent is written as spaces around the block's
		// own margin writer, whose indent token (if any) then appears
		// exactly as many times as the style's indent asks for.
		out := w
		var iw *IndentWriter
		if e.SectionIndent > 0 {
			iw = NewIndentWriter(w, e.SectionIndent, func(_ io.Writer) {
				_, _ = io.WriteString(w, " ")
			})
			out = iw
		}

		if iw != nil {
			// Registered before the margin writer's close so that the
			// defers run in chain order: margin writer first, then
			// the indent writer it writes through.
			defer iw.Close() //nolint:errcheck
		}
		mw := NewMarginWriter(ctx, out, bs.Current().Style)
		defer mw.Close() //nolint:errcheck
		if _, err := io.WriteString(mw, s); err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}

		if e.Newline {
			if _, err := io.WriteString(mw, "\n"); err != nil {
				return fmt.Errorf("glamour: error writing to writer: %w", err)
			}
		}
	} else {
		_, err := bs.Parent().Block.Write(bs.Current().Block.Bytes())
		if err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}
	}

	_, _ = renderText(w, bs.Current().Style.StylePrimitive, e.Style.Suffix)
	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, e.Style.BlockSuffix)

	bs.Current().Block.Reset()
	bs.Pop()
	return nil
}
