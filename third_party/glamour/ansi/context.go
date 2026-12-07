package ansi

import (
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

// MaxSectionIndent is the cap on a heading's section indentation, no matter
// the heading level. Section body content is indented one column beyond its
// heading, so it can reach MaxSectionIndent+1.
const MaxSectionIndent = 12

// sectionBodyIndent is how many columns a section's body content is indented
// beyond its heading (the hanging part of the scheme).
const sectionBodyIndent = 1

// sectionState tracks which section of the document is being rendered, i.e.
// the level of the most recent heading. It lives behind a pointer so that
// elements receiving RenderContext by value can update it.
type sectionState struct {
	// level is the level of the current section; 0 before the first
	// heading, so that content preceding any heading is not indented.
	level int
}

// RenderContext holds the current rendering options and state.
type RenderContext struct {
	options Options

	blockStack *BlockStack
	table      *TableElement

	stripper *bluemonday.Policy

	// pendingImages holds graphics protocol sequences to be written after the
	// current paragraph block has been fully rendered.
	pendingImages *[]string

	// graphicsCommands holds out-of-band graphics protocol sequences, i.e.
	// commands that must be written to the terminal before the rendered
	// document is displayed. These are not part of the rendered document and
	// must be retrieved via [ANSIRenderer.GraphicsCommands] after rendering.
	graphicsCommands *[]string

	// section holds the section of the document currently being rendered.
	section *sectionState
}

// NewRenderContext returns a new RenderContext.
func NewRenderContext(options Options) RenderContext {
	if options.caches == nil {
		// Each renderer gets its own set of image caches, which live and
		// die with it: applications that render new documents with new
		// renderers release the cached images along with them.
		options.caches = newImageCaches()
	}
	options.extraLinkIndex = newExtraLinkIndex(options.ExtraLinks)
	options.brokenDestinationSet = newBrokenDestinationSet(options.BrokenDestinations)
	return RenderContext{
		options:          options,
		blockStack:       &BlockStack{},
		table:            &TableElement{},
		stripper:         bluemonday.StrictPolicy(),
		pendingImages:    &[]string{},
		graphicsCommands: &[]string{},
		section:          &sectionState{level: 0},
	}
}

// resetSection starts a new document render at section level 0, so that
// content preceding the first heading is not indented.
func (ctx RenderContext) resetSection() {
	if ctx.section == nil {
		return
	}
	*ctx.section = sectionState{level: 0}
}

// setSection records the section that follows a heading of the given level.
func (ctx RenderContext) setSection(level int) {
	if ctx.section == nil {
		return
	}
	ctx.section.level = level
}

// sectionLevel returns the level of the section currently being rendered.
func (ctx RenderContext) sectionLevel() int {
	if ctx.section == nil {
		return 1
	}
	return ctx.section.level
}

// sectionIndent returns the indentation of the body content of the section
// currently being rendered: the heading's indentation plus one column. It
// returns 0 before the first heading and when section indentation is
// disabled.
func (ctx RenderContext) sectionIndent() uint {
	if ctx.options.SectionIndentStep <= 0 || ctx.sectionLevel() < 1 {
		return 0
	}
	return headingSectionIndent(ctx.sectionLevel(), ctx.options.SectionIndentStep) + sectionBodyIndent
}

// headingSectionIndent returns the indentation of a heading of the given
// level: (level - 1) * step, capped at [MaxSectionIndent].
func headingSectionIndent(level, step int) uint {
	if step <= 0 || level < 1 {
		return 0
	}
	// Clamp the step first: any step above the cap yields the cap for
	// every level that indents at all, and the small multiplier keeps the
	// product from overflowing.
	step = min(step, MaxSectionIndent)
	indent := uint(level-1) * uint(step)
	return min(indent, MaxSectionIndent)
}

// isBrokenDestination reports whether dest is marked as broken by
// [Options.BrokenDestinations].
func (ctx RenderContext) isBrokenDestination(dest string) bool {
	if len(ctx.options.brokenDestinationSet) == 0 {
		return false
	}
	_, ok := ctx.options.brokenDestinationSet[dest]
	return ok
}

// linkTextStyle returns the style for the text of a link whose resolved
// destination is dest: the regular link text style, or the broken link
// style when the destination is marked broken.
func (ctx RenderContext) linkTextStyle(dest string) StylePrimitive {
	if !ctx.isBrokenDestination(dest) {
		return ctx.options.Styles.LinkText
	}
	return cascadeStylePrimitive(ctx.options.Styles.LinkText, ctx.brokenLinkStyle(), false)
}

// linkStyle returns the style for the destination part of a link whose
// resolved destination is dest.
func (ctx RenderContext) linkStyle(dest string) StylePrimitive {
	if !ctx.isBrokenDestination(dest) {
		return ctx.options.Styles.Link
	}
	return cascadeStylePrimitive(ctx.options.Styles.Link, ctx.brokenLinkStyle(), false)
}

// brokenLinkStyle returns the style used to render links whose destination is
// marked broken: the style config's broken_link entry when it defines one,
// otherwise a built-in default (red, crossed out).
func (ctx RenderContext) brokenLinkStyle() StylePrimitive {
	if !isZeroStylePrimitive(ctx.options.Styles.BrokenLink) {
		return ctx.options.Styles.BrokenLink
	}
	color := "203"
	crossedOut := true
	return StylePrimitive{Color: &color, CrossedOut: &crossedOut}
}

// imageCachesOf returns the renderer's image caches. It is nil only when a
// RenderContext was constructed directly instead of via NewRenderContext;
// the cache methods are nil-safe, so images are simply not cached then.
func (ctx RenderContext) imageCachesOf() *imageCaches {
	return ctx.options.caches
}

// SanitizeHTML sanitizes HTML content.
func (ctx RenderContext) SanitizeHTML(s string, trimSpaces bool) string {
	s = ctx.stripper.Sanitize(s)
	if trimSpaces {
		s = strings.TrimSpace(s)
	}

	return html.UnescapeString(s)
}

// flushPendingImages writes any pending graphics protocol sequences to w.
func (ctx *RenderContext) flushPendingImages(w io.Writer) error {
	for _, seq := range *ctx.pendingImages {
		if _, err := io.WriteString(w, seq); err != nil {
			return fmt.Errorf("glamour: error writing graphics sequence: %w", err)
		}
	}
	*ctx.pendingImages = (*ctx.pendingImages)[:0]
	return nil
}
