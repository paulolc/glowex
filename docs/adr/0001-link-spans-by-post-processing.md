# ADR 0001 — Locate link spans by post-processing glamour's output

Status: superseded by
[ADR 0002](0002-renderer-layer-in-glamour-fork.md) (v1.2.0, 2026-12-06).
Originally proposed with the glowex design, 2026-11-28.

## Context

glowex needs, for every link in a document: its destination, and the span of
its text in the rendered output — to strip glamour's appended URL, to
highlight the selected link, and to walk links in order. glow itself has no
link handling; glamour renders a link as its text followed by a space and the
destination, as printable characters, wrapped in OSC 8 escapes.

Two mechanisms can produce spans:

1. **Post-processing.** Parse the source with goldmark (the parser glamour
   itself uses) to extract links in document order. Render with glamour as
   today. Then locate each link's text in the rendered output sequentially,
   ANSI-aware, whitespace-tolerant across wrapped lines; record the fragments
   as the span and remove the appended ` destination` segment.
2. **Vendored glamour.** Fork glamour behind a Go `replace` directive and add
   a render hook that reports exact spans while rendering.

## Decision

Post-processing (option 1).

## Reasons

- Fork discipline (design Q7): glowex is a minimal-diff fork of glow.
  Vendoring a second, large library doubles the upstream-tracking burden for
  one hook.
- The failure mode is graceful: a link whose span cannot be located is
  skipped in the walk (design R2Q8) — degradation, not corruption.
- Sequential matching in document order resolves the duplicate-text case
  with the only non-arbitrary rule available, and goldmark's AST keeps code
  spans/blocks and images out of the link set by construction.

## Costs and reversal

- Span location is heuristic: pathological renderings (a renderer change
  that alters link text characters, not just styling) can make spans
  unlocatable. The unit fixtures in the design's testing strategy exist to
  catch exactly that if glamour is upgraded.
- If post-processing proves unreliable in practice, reversing this decision
  means vendoring glamour and replacing the span locator behind the same
  interface (`links.go`: source in, spans out). The pager and the walk logic
  do not change.
