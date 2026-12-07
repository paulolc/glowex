# ADR 0002 — Render through the glowex glamour fork

Status: accepted (v1.2.0, 2026-12-06). Supersedes
[ADR 0001](0001-link-spans-by-post-processing.md).

## Context

glowex needs four things from the rendering layer:

1. a link's destination and the exact span of its visible text in the
   rendered output (for the walk, highlighting and status bar);
2. destinations suppressed as visible text everywhere the renderer prints
   them;
3. layout behaviours glowex owns: section indentation by heading depth,
   a small base indent for lists, H1 in ALL CAPS, and heavy-box table
   frames;
4. implicit link injection — filesystem-derived text-to-destination
   pairs that the renderer treats as links while rendering.

ADR 0001 met (1) and (4) by post-processing glamour's output: parse the
source for links, search the rendered text for each link's text
sequentially, tolerate wraps, and strip the appended destination. That
worked but was heuristic, and the v1.2.0 layout behaviours are not
reachable by post-processing without reimplementing the renderer (the
superseded delegation added a 450-line table-frame redrawer and a shadow
lipgloss table merely to recover row boundaries). The renderer already
knows all of it.

## Decision

Consume a fork of glamour that adds the required renderer options and a
two-way link interface, and rewrite the pager's pipeline around it.

- Fork: `github.com/paulolc/glamour`, branch `glowex` at `5edb017`,
  module path unchanged (`charm.land/glamour/v2`). It is a strict
  superset of upstream v2.1.0: every addition is opt-in and the zero
  values render byte-identically to upstream.
- glowex sets `WithLinkDestinationPolicy(LinkDestinationsHidden)`,
  `WithTableFrame(TableFrameHeavyBox)`, `WithSectionIndentation(0)`
  (step 2, cap 8), `WithListBaseIndent(2)` and `WithH1Uppercase()`.
- glowex supplies the filesystem-derived implicit links with
  `WithExtraLinks` (plus `WithLinksInCodeBlocks`) and reads every
  rendered link's destination and fragments from
  `RenderWithLinkMap`. Implicit links are filtered per render segment by
  source byte range.
- glowex keeps its segmented rendering for fenced code, because code
  must run past the centred column to the terminal edge. Section-aware
  segments use the fork's native indentation when a segment starts at a
  top-level heading and apply the indent in the pager when a segment
  starts mid-section.

### Fork consumption mechanism

The fork is checked into this repository under `third_party/glamour/`
and consumed with a relative directory replace:

```
replace charm.land/glamour/v2 => ./third_party/glamour
```

The require line names `v2.1.0` (the upstream baseline); a directory
replace ignores the version.

## Why this mechanism

- **Fresh clone builds with the documented setup.** `go build ./...`
  works after clone; no second checkout, no submodule init, no network
  fetch of the fork. Acceptance is explicitly a fresh clone at a
  different path.
- **The module path stays `charm.land/glamour/v2`.** Imports are ordinary
  glamour imports, so the fork can later be published or swapped in with
  a version bump rather than a code rewrite.
- **Deterministic and reviewable.** The exact fork revision is part of
  the repository and reviewed with the change; there is no ambient
  checkout whose branch could move under the build.
- **The alignment layer is gone.** No ANSI span search, no appended-
  destination suffix stripping, no table-frame redrawing. The pager
  consumes a map the renderer produced while it still knew the cells.
- **The fork documents its own contract.** Its options, semantics and
  assumptions live in `third_party/glamour/docs/glowex-fork.md`.

Rejected alternatives:

- **Publish the fork and require a version.** Cleaner for consumers, but
  the acceptance requires the fresh clone to build from this repository
  as delivered; a proxy-only module would make the build depend on a
  separate publishing step.
- **Absolute `replace` to `/home/pt103441/dev/glamour`.** Works only on
  one machine; violates the fresh-clone requirement.
- **Git submodule.** Adds an initialisation step to "documented setup"
  and a second repository boundary to update; a copy is simpler for a
  single-module program.
- **Keep post-processing (ADR 0001).** Cannot express the renderer-layer
  layout behaviours without duplicating the renderer, and leaves link
  provenance heuristic.

## Consequences

- Updating glamour is a deliberate copy-and-review step: check out the
  desired fork revision and replace `third_party/glamour/` (or use
  `git archive`). Boundaries in `docs/glowex-design.md` require asking
  before rebasing on a new upstream release.
- The repository carries the fork's source (about 1.6 MB excluding
  `.git`), and `go test ./...` at the root does not test the fork itself;
  run tests inside `third_party/glamour` when changing it.
- The link map does not report anchor-only links (they have no OSC 8
  sequence), so that one case keeps a source-order text search.
- The fork's hidden-destination policy is broader than the superseded
  reference: it also hides image URLs (except images without alt text)
  and the numbered reference lists under tables. This is recorded in the
  design's assumptions register.
- Table frames are computed by the renderer with the two border columns
  inside the table's width budget, so framed column widths can differ by
  up to two columns from the superseded post-processed frame; the
  normative frame shape is the same.
- Text sizing inserts terminal rows inside headings; the pager remaps
  link-map line numbers with `utils.TextSizingLineShift`.

## Reversal

Swapping back to a published module means changing the require line and
deleting the replace/copy; the pager's calls are the fork's public API.
Returning to post-processing would mean reintroducing a span locator and
the stripped/redrawn output, i.e. restoring ADR 0001's machinery.
