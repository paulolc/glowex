# glowex backlog

Proposed work, in no priority order. Every entry is a first draft:
the description records the current understanding of the feature so
it can be reviewed and refined before any design or implementation
starts. Status values: `proposed` (described, awaiting refinement),
`noted` (one line, not yet described), `designed`, `in progress`,
`done`.

## B1 — Table of contents

Status: proposed.

An in-pager table of contents for the open document, generated from
its headings. Working description: an overlay (suggested key `t`)
lists the headings in document order, indented by heading level;
arrow keys move through the list, Enter closes the overlay and
scrolls the document to that heading, Esc closes without moving.
Built on the anchor machinery that already exists for `#anchor`
links (GitHub-style heading slugs), so TOC entries and anchor
targets cannot disagree.

To refine: overlay vs. side pane vs. separate screen; whether
heading numbers are shown; behaviour with duplicate heading texts;
whether a `glowex toc <file>` CLI form is also wanted.

## B2 — Collapsible sections and subsections

Status: proposed.

Fold a heading's section — everything up to the next heading of the
same or higher level — down to the heading line alone, and unfold it
again. Working description: a folded section shows an indicator on
its heading (e.g. a marker plus the number of hidden lines); keys
fold/unfold the section at the current position, with fold-all and
unfold-all variants. Content inside a folded section is not visible,
not walkable by the link navigation, and not counted as on the page;
scroll position and selection are adjusted so nothing points into
hidden content.

To refine: exact keys and the mouse interaction (click on a heading
to toggle?); the default state on open (presumably all unfolded);
whether fold state is remembered per document and carried in the
history entries; interaction with anchor jumps into a folded
section (auto-unfold?).

## B3 — http/s links: load online Markdown files in the pager

Status: proposed.

Following an http(s) link whose target is a Markdown file loads and
renders that file in the pager, instead of handing the URL to the
OS opener. This reverses the current F1 rule (http(s)/mailto are
never fetched; Enter hands them to the OS opener) for the Markdown
case only. Working description: the fetch is a plain GET with a
timeout and a size cap; the target counts as Markdown by extension
or content type; relative links inside a remote document resolve
against the remote base URL, so a remote document's own local links
keep working; history spans local and remote documents uniformly,
and back returns across the boundary. A failed fetch, a non-Markdown
target, or an over-size response produces a status-bar message and
no navigation. Non-Markdown http(s) links keep the current
behaviour (OS opener); mailto is unchanged. Nothing but the
document itself is fetched — no images or other subresources.

To refine: caching (none, in-memory per session, on disk?);
redirect policy; whether private/authenticated URLs are in scope;
whether the CLI print path also gains URL input.

## B4 — Indented sections

Status: proposed — the meaning itself is the first thing to refine.

Working interpretation: the rendered page shows the document's
hierarchy through indentation. The body of a section is indented
relative to its parent section, in proportion to heading depth, so
an H3's content sits visibly inside its H2, which sits inside its
H1. The indentation accumulates inside the centred column and so
consumes text width at depth; code blocks presumably keep the
existing rule (left edge shared with their section's prose, running
to the terminal's right edge).

Alternative interpretation to consider: indentation applies only to
the table of contents (B1), not to the rendered body.

To refine: which interpretation is meant; the per-level step
(fixed spaces? configurable? capped at a maximum depth?); whether
headings themselves are indented or only bodies; the interaction
with the column width and `max-indent` settings.

## B5 — "Out-of-place" links

Status: proposed — syntax and scope to be settled in refinement.

Links whose definition sits apart from their use. A definition
placed out of place — typically in a links section at the end of
the document, but in principle anywhere — binds a label to a
destination, and occurrences of that label elsewhere in the
document become navigable links, with no link syntax at the point
of use. This is the mdh link-catalog idea arriving in glowex; the
mdh forms are the leading syntax candidate:

    - [-> Genesis](<bible-books/Books of the Bible/Genesis.md>)
    - [-> Genesis]            (bare form, destination by convention)

Standard Markdown reference definitions (`[label]: dest`) are the
other candidate. Working description: matched occurrences follow
the same rules as implicit links (case-sensitive, word-bounded,
longest match wins, every occurrence linked); explicit inline links
at the point of use win over out-of-place definitions, and
out-of-place definitions win over implicit filesystem links.

To refine: the syntax set (mdh catalog, reference definitions, or
both); scope — mdh matches only occurrences *before* the definition
line, while implicit links match anywhere in their section; how
definition lines themselves render (as `→ Label`, dimmed, or
hidden); duplicate labels (first wins? diagnostic?); whether a
missing destination is styled as broken.

## B6 — History (previous/next) covers intra-page anchor jumps

Status: open item — requires further discussion (Paulo, Dec 1, 2026)
before any design or implementation.

Extend link navigation history so that anchor navigation is a
first-class part of the previous/next (shift+← / shift+→) sequence,
uniformly. Today the coverage is partial: following a pure
in-document anchor link (`#heading`) does push a history stop and
back/forward restores the scroll position (there is a test for the
push), but the anchor case is not treated uniformly:

- A cross-file anchor follow (`other.md#section`) is folded into
  the target file's single history entry — the entry is created at
  offset 0 and the anchor applied afterwards — instead of being a
  distinct stop with its own position.
- Anchor stops store no selection (`sel` is -1), so arriving at an
  anchor stop via previous/next selects nothing, even when a link
  sits at the destination.
- The design's history cap of 100 entries is not enforced anywhere;
  anchor stops multiply entries, so the cap starts to matter.

Working description of the finished behaviour: every anchor jump —
in-document or cross-file — is its own history stop storing path,
scroll offset, and selection, exactly like a file navigation;
previous/next steps through file and anchor stops in the order they
happened, restoring position (and selection, where one is stored)
at each; the 100-entry cap applies to the combined sequence.

To refine: whether an anchor stop should select the first link at
or after the destination heading on arrival; whether repeated
follows of the same anchor create repeated stops or collapse;
whether following an anchor to the heading already in view is a
stop at all.

## Also noted (from the mdh plan; one line each, undescribed)

- Link-catalog diagnostics and a `check` command (mdh MDH001–007).
- Project-root confinement for navigation (`--root`, traversal and
  symlink escape rejected).
- Broken-link styling for explicit links whose target is missing.
- ASCII fallback rendering mode (`--ascii`).
- `mdh.style` stylesheet discovery (key=value; width, alignment,
  semantic colours) as an alternative to glamour styles.
- `mdhed`, a link-aware editor with link discovery and preview.
