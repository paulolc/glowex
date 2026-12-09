package ansi

import (
	"bytes"

	"github.com/charmbracelet/x/ansi"
)

// BlockStack is a stack of block elements, used to calculate the current
// indentation & margin level during the rendering process.
type BlockStack []BlockElement

// Len returns the length of the stack.
func (s *BlockStack) Len() int {
	return len(*s)
}

// Push appends an item to the stack.
func (s *BlockStack) Push(e BlockElement) {
	*s = append(*s, e)
}

// Pop removes the last item on the stack.
func (s *BlockStack) Pop() {
	stack := *s
	if len(stack) == 0 {
		return
	}

	stack = stack[0 : len(stack)-1]
	*s = stack
}

// Indent returns the current indentation level of all elements in the stack.
func (s BlockStack) Indent() uint {
	var i uint

	for _, v := range s {
		if v.Style.Indent != nil {
			i += *v.Style.Indent
		}
		if v.SectionIndent > 0 {
			i += uint(v.SectionIndent)
		}
	}

	return i
}

// tokenExtra returns the cells the stack's indent tokens occupy beyond
// the one cell per unit that Indent counts. A block's style indent is
// a count of its indent tokens, and a token can be wider than one
// cell — a blockquote's bar token ("│ ") occupies two. The extra is
// charged only when a fork option that changes the wrap is in play
// (section indentation, or hidden link destinations — the glowex
// pager's always-on options): with fully default options the
// rendering is upstream's, byte for byte, latent under-budget and
// all; with them, wrapped lines routinely fill the budget exactly,
// and the uncharged cell pushes them past an outer block's wrap
// width, which sheds their last word outside the quote.
func (s BlockStack) tokenExtra() uint {
	var i uint

	for _, v := range s {
		if v.Style.Indent != nil {
			if w := indentTokenWidth(v.Style); w > 1 {
				i += *v.Style.Indent * uint(w-1)
			}
		}
	}

	return i
}

// indentTokenWidth returns the cell width of a block style's indent
// token, defaulting to the single space used when the style sets none.
func indentTokenWidth(s StyleBlock) int {
	if s.IndentToken == nil {
		return 1
	}
	if w := ansi.StringWidth(*s.IndentToken); w > 0 {
		return w
	}
	return 1
}

// Margin returns the current margin level of all elements in the stack.
func (s BlockStack) Margin() uint {
	var i uint

	for _, v := range s {
		if v.Style.Margin == nil {
			continue
		}
		i += *v.Style.Margin
	}

	return i
}

// Width returns the available rendering width.
func (s BlockStack) Width(ctx RenderContext) uint {
	indent := s.Indent()
	if ctx.options.SectionIndentStep > 0 ||
		ctx.options.LinkDestinationPolicy == LinkDestinationsHidden {
		indent += s.tokenExtra()
	}
	if indent+s.Margin()*2 > uint(ctx.options.WordWrap) {
		return 0
	}
	return uint(ctx.options.WordWrap) - indent - s.Margin()*2
}

// Parent returns the current BlockElement's parent.
func (s BlockStack) Parent() BlockElement {
	if len(s) == 1 {
		return BlockElement{
			Block: &bytes.Buffer{},
		}
	}

	return s[len(s)-2]
}

// Current returns the current BlockElement.
func (s BlockStack) Current() BlockElement {
	if len(s) == 0 {
		return BlockElement{
			Block: &bytes.Buffer{},
		}
	}

	return s[len(s)-1]
}

// With returns a StylePrimitive that inherits the current BlockElement's style.
func (s BlockStack) With(child StylePrimitive) StylePrimitive {
	sb := StyleBlock{}
	sb.StylePrimitive = child
	return cascadeStyle(s.Current().Style, sb, false).StylePrimitive
}
