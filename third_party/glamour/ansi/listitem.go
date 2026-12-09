package ansi

import (
	"io"
	"strconv"
)

// An ItemElement is used to render items inside a list.
type ItemElement struct {
	IsOrdered   bool
	Enumeration uint
}

func (e *ItemElement) base(ctx RenderContext) *BaseElement {
	if e.IsOrdered {
		return &BaseElement{
			Style:  ctx.options.Styles.Enumeration,
			Prefix: strconv.FormatInt(int64(e.Enumeration), 10), //nolint:gosec
		}
	}
	return &BaseElement{
		Style: ctx.options.Styles.Item,
	}
}

// Render renders an ItemElement's opening half: the bullet or
// enumeration and the item style's prefixes. The item's children render
// after it.
func (e *ItemElement) Render(w io.Writer, ctx RenderContext) error {
	return e.base(ctx).RenderEnter(w, ctx)
}

// Finish renders an ItemElement's closing half: the item style's
// suffixes, which therefore land after the item's content. Rendering
// them on entry (as a leaf element would) put the block suffix
// immediately after the bullet, before the item's text.
//
// The writer the walk hands a finisher is the parent block's buffer,
// which suits elements that push their own block on entry and flush it
// on exit. An item pushes nothing: its entry output went to the
// current block's buffer (the enclosing list's), so its suffixes are
// written there too, after its children.
func (e *ItemElement) Finish(_ io.Writer, ctx RenderContext) error {
	return e.base(ctx).RenderExit(ctx.blockStack.Current().Block, ctx)
}
