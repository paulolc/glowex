# glowex backlog

Proposed work, in no priority order, split in two parts: items
still to be implemented, and items already implemented, kept
for the record with the version that delivered them. Every
entry is a first draft: the description records the current
understanding of the feature so it can be reviewed and
refined before any design or implementation starts. Status
values: `proposed` (described, awaiting refinement), `noted`
(one line, not yet described), `designed`, `in progress`,
`done`.

## Still to be implemented

### Open items for discussion

Every open question from the items below, collected for later
discussion with Paulo. Nothing here is decided; each entry points
at the backlog item it belongs to.

- **B1 (table of contents):** overlay, side pane, or separate
  screen? Heading numbers shown? Behaviour with duplicate heading
  texts? Is a `glowex toc <file>` CLI form also wanted?
- **B2 (collapsible sections):** which keys fold/unfold, and does a
  mouse click on a heading toggle it? Default state on open (all
  unfolded)? Is fold state remembered per document and carried in
  history entries? Does an anchor jump into a folded section
  auto-unfold it?
- **B3 (HTML links via converter):** which converter, and its
  invocation contract (HTML on stdin, Markdown on stdout? a
  base-URL flag)? Who resolves relative links — the converter or
  glowex? Caching — none, in-memory, or on disk? Redirect policy?
  Are private/authenticated URLs in scope? Does the CLI print
  path also gain URL input?
- **B7 (form widgets), family-wide:** source syntax — native
  Markdown where it exists, HTML forms, a glowex convention, or a
  mix? State — presentational only, in-memory, persisted per
  document, or written back into the file? Does a submission
  concept exist, and if so what is its target? Do widgets join the
  link walk or get their own navigation cycle?
- **B7.1 (checkboxes):** does toggling ever write back to the file?
- **B7.2 (option circles):** the grouping rule, given Markdown has
  no radio construct.
- **B7.3 (text inputs):** single-line or multi-line? A masked
  (password) variant? Length limits?
- **B7.4 (buttons):** what actions exist — link, anchor jump,
  widget toggle, submission?
- **B8 (sidenotes):** which margin — right, left, or split? The
  minimum terminal width for sidenotes, and the fallback below it
  (endnotes)? How long may a note be, and how do colliding notes
  stack? Do markers join the link walk, and what does following one
  do? How do sidenotes share the margin with `max-indent`?
- **B9 (scrollable code blocks):** which blocks qualify — code
  only, or box diagrams too? How is a block focused and unfocused,
  and which keys pan? Is the pan offset remembered per block? What
  does the overflow indicator look like? How do links inside a
  panned block behave?
- **B12 (breadcrumb bar):** does it take a row from the viewport
  or overlay it? Separator and level markers? Truncation when the
  path is long — drop the highest levels first? Configurable
  on/off? Hidden for files without headings?
- **B13 (TOC sidebar):** width — fixed, proportional, resizable?
  The toggle key (`t`)? Auto-collapse rule — expand only the
  current section's branch? Does the document column narrow or
  does the sidebar overlay? Clicking a heading jumps (anchor
  machinery)? Duplicate heading texts?
- **B15 (in-page search):** dialog form — bottom input line or
  overlay? Incremental search while typing, or on Enter? Keys
  for next/previous (`n`/`N`)? Case rule — exact, insensitive,
  or smart-case? Does the search persist across documents?
  Wrap-around at the ends? Do jumps join the history?

### B1 — Table of contents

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

### B2 — Collapsible sections and subsections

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

### B3 — http/s links: load web pages in the pager, HTML converted to Markdown

Status: proposed (revised Dec 9, 2026: previously scoped to online
Markdown files only; Paulo widened it to HTML pages converted by
an external converter).

Following an http(s) link loads and renders the target in the
pager, instead of handing the URL to the OS opener. This reverses
the current F1 rule (http(s)/mailto are never fetched; Enter hands
them to the OS opener) for http(s). Working description: the fetch
is a plain GET with a timeout and a size cap. A Markdown target
(by extension or content type) renders directly. An HTML target
is converted to Markdown by an external command-line HTML-to-
Markdown converter (like web2md), and the converted Markdown goes
through the ordinary rendering pipeline, so the page gets
glowex's sections, links, walk and history like any local
document. This follows B14's pattern: an external process does
the conversion, glowex owns the result; a config value names the
converter command, and an empty value disables HTML loading
(Markdown targets still load). Relative links in the converted
Markdown resolve against the page's URL, so a remote document's
own links keep working, and following one of them to another HTML
page converts that page the same way; history spans local and
remote documents uniformly, and back returns across the boundary.
A failed fetch, a failed or missing converter, or an over-size
response produces a status-bar message and no navigation — there
is no raw-HTML fallback, since glowex renders Markdown only.
mailto is unchanged. Nothing but the document itself is fetched
by glowex — no images or other subresources.

To refine: the converter and its invocation contract (HTML on
stdin and Markdown on stdout? file arguments? does it take the
page URL, so it can absolutise relative links itself — or does
glowex resolve them against the base URL after conversion?);
caching (none, in-memory per session, on disk keyed by URL, like
the mermaid cache?); redirect policy; whether
private/authenticated URLs are in scope (a plain GET carries no
cookies); whether the CLI print path also gains URL input; what
a remote document's identity is in history and the session state
(the URL as its path?).

### B7 — Form widgets

Status: proposed. A family of features, one subfeature per widget
type (B7.1–B7.5 below), each independently refinable and
implementable.

Markdown documents can contain form-like elements; today glowex
renders them as inert text (a task list's `[ ]` / `[x]` prints
literally). This feature family makes them live widgets in the
pager: rendered distinctly, reachable by the link walk or their own
navigation, and operable by keyboard and mouse. What a widget does
with its value — state, persistence, any notion of submission — is
the central open question for the whole family (see below); the
subfeatures differ only in the control itself.

#### B7.1 — Checkmark boxes (checkboxes)

A box that toggles between checked and unchecked when activated
(click, or Enter/Space while selected). The natural source syntax
is the task-list item (`- [ ]` / `- [x]`) that documents already
contain. Open: does toggling change only the pager's in-memory
state, offer to write the change back to the file, or neither
(read-only rendering of the box as a widget)?

#### B7.2 — Option circles (radio buttons)

A group of mutually exclusive options: activating one selects it
and clears the others in its group. Needs a grouping rule (adjacent
list items? a named group in the syntax?) and a source syntax —
Markdown has no native radio construct, so this likely requires a
glowex convention or an HTML form source.

#### B7.3 — Text input boxes

A single-line (or multi-line?) field the reader can type into,
with a visible cursor and editing keys while it holds focus.
Focus enters and leaves the pager key flow deliberately (typing
must not trigger pager commands). Open: initial content from the
document, maximum length, masked/password variant.

#### B7.4 — Buttons

A labelled, activatable element. The rendering and activation are
easy; the semantics are the feature: a button with no defined
action is decoration. Candidate actions to refine: follow a link
(a button-shaped link), jump to an anchor, toggle a widget group,
or a future submission concept.

#### B7.5 — Dropdowns (selects)

A collapsed field showing the current choice; activation opens a
list of options (overlay, like the proposed TOC in B1), arrow keys
move, Enter chooses, Esc cancels. Single-choice at first;
multi-choice is a separate question.

#### Family-wide questions to refine

- Source syntax: native Markdown where it exists (task lists),
  HTML forms (`<input>`, `<select>`, `<button>` — currently HTML is
  stripped to text), or a glowex-specific convention, or a mix.
- State: purely presentational, in-memory for the session,
  persisted per document, or written back into the file.
- Submission: is there one? A form with inputs and a button implies
  an action on submit; Markdown has no target concept, so this
  needs inventing (write values to a file? hand to an external
  command? nothing — widgets as a reading/note-taking aid only).
- Navigation: widgets join the existing link walk as stops, or get
  a separate Tab-style cycle; how the status bar describes a widget
  stop; mouse hit-testing reuses the link fragment machinery.

### B8 — Sidenotes

Status: proposed.

Notes rendered in the margin beside the page column instead of
inline or collected at the end — the Tufte pattern: the marker
sits in the text, the note sits next to the passage it annotates.
Working description: on a terminal wide enough to have margins
beside the centred column, a note's text renders in the margin
area, vertically aligned with (or as close as possible to) the
line carrying its marker; the marker itself is a small number or
symbol in the prose. On a terminal too narrow for a usable margin,
the fallback is endnotes — the notes collected at the end of the
document, with markers that jump to them like anchor links.

The natural source is the footnote syntax documents already use
(`[^1]` in text, `[^1]: text` as the definition), which glowex
currently does not process at all: references print literally and
definitions print as plain paragraphs. B8 therefore also fixes
footnotes, by giving them somewhere real to go.

To refine: margin side (right, left, or split by note parity?);
minimum terminal width for sidenotes and the exact fallback
behaviour below it; how much of the margin a note may take and how
long notes wrap or truncate; collision handling when several
markers land close together; whether markers join the link walk
and what following one does (highlight the note? jump in fallback
mode only?); interaction with `max-indent`, which already competes
for the same margin space.

### B9 — Scrollable code blocks past the terminal limit

Status: proposed.

Code and preformatted blocks are never wrapped and never clipped at
the column (settled rule); they run to the terminal's right edge —
and are hard-clipped there. A line longer than the terminal is
therefore cut off, and its overflow cannot be read at all. This
item makes such a block horizontally scrollable: when a block
contains lines wider than the space available to it (terminal width
minus the centred margin), the block can be panned sideways to
reveal the rest of its lines, with an indicator showing that more
content exists off the right edge (and, once panned, off the left).

Working description: panning is per block, not global — the prose
around the block does not move. The block gains focus deliberately
(a key or a click while the view is on the block), arrow keys pan
while it holds focus, and focus leaves as deliberately as it came;
vertical scrolling remains the pager's throughout.

To refine: which blocks qualify — fenced/indented code only, or
also box-diagram preformatted paragraphs (which have the same
overflow and more readers)? How focus is entered and left, and
which keys pan; whether the horizontal offset is remembered per
block across scrolling and history; the overflow indicator's form;
the interaction with links inside code blocks (implicit links are
matched there — panning moves their screen cells, so hit-testing
and the walk must account for the offset).

### B10 — Source copy for a selection

Status: noted — low priority (Paulo, Dec 8, 2026).

Copy the Markdown source corresponding to a rendered selection,
instead of the rendered text the v1.3.x selection copies. Raised
and set aside during the v1.3.1 discussion: the natural gesture,
Shift+drag, is intercepted by mainstream terminals for their own
native selection and never reaches the app, so the gesture would
have to be Ctrl+drag (forwarded by xterm and Windows Terminal, the
modifier visible in the mouse event). The substantive problem is
the mapping: rendering wraps lines, inserts section indentation,
draws table borders, hides link destinations, and uppercases H1
text, so a rendered range has no exact source counterpart; plain
paragraphs admit a heuristic match, tables, code blocks, and
headings degrade or fail. Needs its own design — gesture
confirmation per terminal, mapping rules, failure behaviour —
before any implementation.

### B12 — Breadcrumb bar: the header path of the visible text

Status: proposed (Paulo, Dec 8, 2026).

A one-line bar frozen at the top of the pager showing the
breadcrumb of headers governing the visible text: the chain of
headings (H1, then its H2, then its H3, …) under which the first
visible line sits. Scrolling updates the bar — entering a new
section replaces that level in the chain and drops the levels
below it — so the reader always sees where in the document's
hierarchy they are, even deep inside a long section whose heading
has scrolled away.

Working description: the bar shows the heading texts in hierarchy
order with a separator between levels; text before the document's
first heading shows an empty bar (or none); a path too long for
the bar truncates from the left, keeping the deepest levels — the
current section is the most informative end, the same principle as
the status bar's link destination (design F2).

To refine: whether the bar takes a row from the viewport or
overlays it; the separator and whether levels carry markers or
numbers; the truncation order when the path overflows (drop the
highest levels first?); whether it is configurable (on/off, and
the config key); behaviour for files without headings (code files:
bar hidden?); the relation to B1's table of contents (the bar as
the TOC's entry point — click or `t` on it?).

### B13 — TOC sidebar: auto-collapsing hierarchical navigation

Status: proposed (Paulo, Dec 8, 2026).

A table-of-contents navigation sidebar on the left of the pager:
the document's headings as an indented hierarchy. The tree is
automatically collapsible — the branch containing the current
section stays expanded while the other branches collapse — and
the title of the section currently visible is highlighted, so the
sidebar always shows both the document's structure and the
reader's place in it. This settles the form question B1 left open
(overlay vs side pane vs separate screen) in favour of the left
sidebar, and shares its "where am I" machinery with B12's
breadcrumb bar: the highlighted title is the deepest heading
governing the top visible line, the same heading B12's bar ends
at.

Working description: the sidebar lists headings in document
order, indented by level; ancestors of the current section are
expanded, everything else is collapsed to its heading line;
scrolling moves the highlight and re-folds the tree accordingly;
selecting a heading in the sidebar jumps to it (the anchor-jump
machinery, so jumps are history stops under B6).

To refine: the sidebar's width (fixed columns, a proportion of
the terminal, resizable?) and whether the document column narrows
to make room or the sidebar overlays it; the toggle key (`t`, as
B1 suggested?) and whether the sidebar can hold keyboard focus;
the exact auto-collapse rule (expand the current section's
children too, or only its ancestors?); mouse behaviour (click a
title to jump, click a fold marker to expand/collapse manually —
and do manual folds survive scrolling?); truncation of long
titles; duplicate heading texts (shared with B1); behaviour in
documents without headings.

### B15 — In-page search (`/`)

Status: proposed (Paulo, Dec 9, 2026).

Pressing `/` opens a dialog to input a search string; confirming
it searches the open document, highlights every occurrence in
the rendered page, and next/previous keys step through the
occurrences, scrolling each into view — the vim/less pattern.

Working description: `/` opens the input (a bottom input line,
in the status area); typing edits the string, Enter confirms and
searches, Esc cancels and restores the previous state. The
search runs over the document's rendered text — what is on the
page is what is searched, code blocks included, hidden link
destinations excluded. Occurrences are painted through the same
fragment-styling machinery as links and the text selection, in a
style distinct from both; the current occurrence is
distinguished from the rest (as the selected link is
distinguished from unselected ones). Next/previous move the
current occurrence and scroll it into view; the status bar
shows the position (`3/17`) and the search string. A search with
no occurrences reports so in the status bar and changes nothing.

To refine: the dialog's form (bottom line vs overlay) and
whether search is incremental while typing or only on Enter;
the next/previous keys (`n`/`N` are the convention — do they
work only right after a search, or whenever a search is
active?); case sensitivity (exact, case-insensitive, or
smart-case: insensitive unless the string contains an
uppercase letter); wrap-around at the first/last occurrence
(wrap with a notice, or stop?); whether the search persists
when another document is opened (and its occurrences recomputed
there); whether search jumps are history stops (presumably
not — they are within-page movement — but Esc is currently
history Previous, so the dialog's modal keys need care);
interaction with the link walk and the text selection (does
starting a search clear a selection? does following a link
keep the highlights?).

### Also noted (from the mdh plan; one line each, undescribed)

- Link-catalog diagnostics and a `check` command (mdh MDH001–007).
- Project-root confinement for navigation (`--root`, traversal and
  symlink escape rejected).
- Broken-link styling for explicit links whose target is missing.
- ASCII fallback rendering mode (`--ascii`).
- `mdh.style` stylesheet discovery (key=value; width, alignment,
  semantic colours) as an alternative to glamour styles.
- `mdhed`, a link-aware editor with link discovery and preview.

## Already implemented

### B4 — Indented sections

Status: done (v1.2.0) — implemented at the renderer layer through the
checked-in glamour fork. See design V3 and ADR 0002; the per-line
indent model and the segmented-rendering boundary are in the design's
assumptions register.

Working interpretation, now settled: the rendered page shows the
document's hierarchy through indentation. The body of a section is
indented relative to its parent section, in proportion to heading depth,
so an H3's content sits visibly inside its H2, which sits inside its H1.
The indentation accumulates inside the centred column and so consumes
text width at depth; code blocks keep the existing rule (left edge shared
with their section's prose, running to the terminal's right edge).
Headings are indented at their own level; the step is 2 spaces per level,
capped at 8; content before the first heading is level 0.

The alternative interpretation — indentation only in the table of
contents (B1) — was not taken.

### B5 — "Out-of-place" links

Status: done (v1.6.0, Dec 8, 2026).

Links whose definition sits apart from their use. A definition
binds a label to a destination, and occurrences of that label
become navigable links, with no link syntax at the point of use.

Settled in refinement (Paulo, Dec 8, 2026):

- **Syntax: Standard Markdown reference definitions** —
  `[label]: destination`. The mdh catalog forms are dropped.
  The definition lines themselves are dropped from the rendered
  document, as standard Markdown renderers drop them; the label
  is the matchable text, matched the same way regular (implicit)
  hyperlinks match their text.
- **Scope: the section block where the definition sits.** A
  definition binds occurrences within its own section (the
  heading block containing it), not document-wide — a deliberate
  departure from standard Markdown, where reference definitions
  are global to the document.
- **Block scope:** a definition block placed *immediately after*
  a figure or a code block is scoped to that figure or block:
  its labels bind occurrences inside the block's content. (This
  is the mechanism that makes links inside code blocks and
  figures definable at all.)
- **Mermaid diagrams: no links** (Paulo, Dec 8, 2026,
  superseding the clickable-diagram provision): occurrences
  inside substituted diagram art never bind, and a definition
  block after a mermaid block falls back to section scope.

Working description: matched occurrences follow the same rules
as implicit links (word-bounded, longest match wins, every
occurrence linked); explicit inline links at the point of use
win over out-of-place definitions, and out-of-place definitions
win over implicit filesystem links.

Settled at implementation (v1.6.0): label matching is exact and
case-sensitive, like implicit links (the standard
case-insensitive label identity applies only to bracketed
reference uses, which keep their standard document-global
semantics — the section scope governs the bare-label matching);
duplicate labels within one scope — the first definition wins;
a missing destination is not styled as broken (following it
gives the usual missing-target message); a figure's scope is
its alt text, which the renderer renders as the image's own
hyperlink, so definitions after a figure bind nothing as bare
text in this version (linking inside alt text would need a
glamour fork change).

### B6 — History (previous/next) covers intra-page anchor jumps

Status: done (v1.4.0, Dec 8, 2026).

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

Settled in discussion (Paulo, Dec 8, 2026):

- An anchor stop, arrived at via previous/next, selects the first
  link at or after the destination heading (page-local, the rule
  the walk uses when it enters a page).
- An anchor jump always scrolls the page so the anchor heading is
  at the top. A jump therefore creates a stop whenever it moves
  the view; the only no-op is a jump to the anchor already at the
  top, which creates none.
- The history cap is configurable (a config value; 100 remains
  the default), applied to the combined file+anchor sequence,
  dropping the oldest entries.

Working description of the finished behaviour: every anchor jump —
in-document or cross-file — is its own history stop storing path,
scroll offset, and selection, exactly like a file navigation;
previous/next steps through file and anchor stops in the order they
happened, restoring position (and selection, where one is stored)
at each; the configurable cap applies to the combined sequence.

Settled as well: repeated follows of the same anchor create
repeated stops — browser behaviour. The single exception is the
no-op jump (the anchor is already at the top of the page), which
creates no stop; a navigation that changes nothing is not a stop.

Added at implementation (Paulo, Dec 8, 2026): Esc is history
Previous — it loads the previous stop, and at the oldest stop it
returns to the file listing. The status bar shows "ESC - Previous"
in place of the Shift+←/→ hint (the bindings remain).

### B11 — Resume where the previous session left off

Status: done (v1.4.1, Dec 8, 2026).

Starting glowex with no file argument currently opens the file
browser. Instead, it should reopen the previous session where it
left off — controlled by a config switch that chooses between
resuming and opening the file browser (the current behaviour).
A file argument on the command line is unaffected: it opens the
named file, as today.

Settled (Paulo, Dec 8, 2026): the full history stack persists —
every stop (path, scroll offset, selection, anchor mark) plus the
reader's position within it — so previous/next and Esc keep
working across a restart, on B6's stop model.

As built (v1.4.1): the state is a JSON file
(`glowex-state.json`) beside the config file, written on every
navigation and when the pager unloads to the listing, capturing
the current stop's live offset and selection at write time (a
scroll with no following navigation is captured by the next
navigation or the unload, not on its own). The config switch is
`resume` (default on; off restores the browser start). A stop
whose file no longer exists is dropped at load; the position
falls back to the nearest surviving stop at or before it, and to
the file browser when nothing survives. A document changed on
disk is simply re-read and re-rendered, its stops keeping their
recorded offsets.

### B14 — Render Mermaid diagrams via an external mermaid-to-text renderer

Status: done (v1.5.0, Dec 8, 2026).

Markdown documents carry Mermaid diagrams as fenced code blocks
tagged `mermaid`; today they render as source text. glowex should
instead hand the diagram source to an existing external
mermaid-to-text command-line renderer and show its ASCII/Unicode
output in place of the block (settled by Paulo, Dec 8, 2026: a
text renderer — not the image route of the official `mmdc`
CLI, which would need a terminal graphics protocol the pager
does not have).

Working description: when a document containing a `mermaid` block
is rendered, each block's source goes to the configured external
command; its text output replaces the block in the pager and
flows like any other preformatted block. A renderer that is
missing or fails leaves the source block as-is (today's
behaviour), with at most a status note. Results are cached by
diagram content hash.

As built (v1.5.0): the renderer is figurehead 0.5.0 (Paulo's
choice), invoked as `convert --color never` with the source on
stdin; the command is the `mermaid_renderer` config value
(default `figurehead` on PATH, an absolute path may be given,
empty disables). The substitution is a pre-render step in glowex
(`ui/mermaid.go`), the fork untouched. The cache is keyed by
renderer path + diagram source under the user cache directory;
a missing/failing renderer leaves the source block as-is. The
CLI print path still prints the source. Remaining open: diagram
width against the text column (over-wide output is B9's
question).
