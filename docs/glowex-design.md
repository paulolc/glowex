# Design: glowex

A fork of glow (charmbracelet/glow, v3 line at commit `8b0600f`) that turns
the pager into a browser: hyperlinks you can walk with the cursor keys,
destinations in the status bar instead of inline, and prose wrapped in a
centred 80-column column.

Decisions were settled in three grilling rounds with Paulo (2026-11-28).
Round/Question references (Q1–Q8, R2Q1–R2Q8, D1–D6) point at those
settlements.
Terms are defined in `../GLOSSARY.md`. The one architectural choice is
recorded in `adr/0001-link-spans-by-post-processing.md`.

## Objective

glow already lists a directory's markdown files and opens one for viewing,
but the viewing is static: links are dead text, and glamour appends each
link's URL right after its text, breaking the reading line. glowex makes the
pager behave like a browser while remaining, underneath, an unmodified-as-
possible glow. Its flagship feature (F0) goes further than a browser:
strings in a document become links *implicitly*, derived from the
filesystem layout that mirrors the document's own heading tree — no link
syntax in the source at all.

Success is a reader who can open a directory of interlinked notes, walk the
links of a page with the arrow keys, see where each link leads before
following it, follow it, and come back — with prose sitting in a calm
centred column and code left unwrapped.

## Scope

Four features, all in the TUI pager only. The CLI print path keeps glow's
existing behaviour when it is used — but launching glowex on a single
file now opens the TUI by default (Paulo, 2026-11-28): when both stdin
and stdout are terminals, a file argument routes to the TUI without
needing `-t`. Printing remains the behaviour when either stream is not
a terminal (pipes, redirection, scripts), for `-` (stdin), and when a
pager (`-p`) is requested.

- **F0 — Implicit links** (round D, D1–D6): the flagship feature
- **F1 — Link walking and following** (Q2–Q5, R2Q2–R2Q4, R2Q7, R2Q8)
- **F2 — Destination in the status bar; no URL in the text** (feature ask 2,
  R2Q5)
- **F3 — Centred column** (feature ask 3, Q6, R2Q6)

Out of scope: the mdh end-of-document link-catalog syntax (glowex derives
its implicit links from the filesystem instead — F0); fetching remote
content; horizontal scrolling; editing; any removal of upstream glow
features (Q7).

## Facts from the source (verified 2026-11-28)

- glow has **no link code at all**; links are glamour's. Glamour renders a
  link as `text` + space + destination as printable characters (except bare
  `#anchor` destinations, which get no suffix), wrapped in OSC 8 escapes.
- The pager (`ui/pager.go`) is a bubbles viewport over glamour's rendered
  string; it already has a 1-line status bar (document note, scroll %,
  help hint) plus a transient status-message mode.
- Glamour never wraps code-block lines; glow truncates long lines only in
  its line-number path. The pager has no horizontal scrolling; ←/→/esc in
  the pager return to the listing.
- Width today: flag/config `width`, default resolving to terminal width
  capped at 120, else 80. Config file `glow.yml` (viper); template already
  carries `width: 80`.

## F0 — Implicit links

The feature glowex exists for. A document's strings become links without
any link syntax in the source, because the filesystem already encodes the
catalog: directories mirror the document's heading tree, and a file's name
is the string it links.

### The convention

- Opening a document `…/<name>.md` defines its **link root**: the sibling
  directory `…/<name>/`, if it exists. No link root, no implicit links.
- Every position in the document belongs to a **section path**: the
  heading texts of the headings above that position, outermost first,
  using heading text verbatim (trimmed) as the components. Text before
  the first heading (the preamble) has an empty path.
- **Path compression** (amended Nov 28, 2026, replacing the orphan-level
  rule): the path is built only from headings that actually exist — a
  skipped or missing heading level contributes no component at all. A
  section under an H2 with no H1 above it has the one-component path of
  that H2; a section under H1 → H3 has a two-component path. Known
  trade-off, accepted: level position is not preserved, so the same
  heading text at two different levels under one parent resolves to the
  same directory.
- For a section with path `H1/…/Hn`, the **candidate set** is the set of
  markdown files (glow's extensions) sitting directly in
  `<link root>/H1/…/Hn/` — no recursion (D3). The scan is taken fresh at
  each render, so a file created while reading appears on the next
  render/reload.
- A candidate's name without its extension is a **match string**. Every
  occurrence of a match string within that section is an implicit link to
  that file (D1).

Worked example (Paulo's): `./bible-books.md` is open; the file
`./bible-books/Books of the Bible/Jeremiah.md` exists. Every `Jeremiah`
inside the H1 section "Books of the Bible" links to that file; a
`Jeremiah` anywhere else in the document does not. If "Books of the
Bible" were an H2 with no H1 above it, the path would be the same —
compression contributes no component for the missing H1.

### Matching (D1)

- Case-sensitive; the string must match the filename exactly.
- Word-bounded: a boundary is any character that is not a letter or
  digit. Box-drawing characters, punctuation and whitespace all delimit —
  which is what makes names inside box diagrams matchable.
- When candidates overlap at a position (`John`, `John Mark`), the
  longest match wins.
- **Implicit matching reaches into fenced and indented code blocks.**
  This is deliberate: the bible-books box diagram is a code block, and its
  book names are the links that matter most. It does *not* reach into
  inline code spans in prose (D5).

### Exclusions (D4)

- Text already inside an explicit markdown link is never implicitly
  matched — no double links; the explicit link wins.
- Heading lines themselves are never matched: a heading is structure.

### Properties

- An implicit link is always of file kind. Its destination *as authored*,
  for the status bar (F2), is the path relative to the document's
  directory, e.g. `bible-books/Books of the Bible/Jeremiah.md`.
- Implicit links join the same link table as explicit links and are
  indistinguishable from them downstream: same page-local walk (F1), same
  status-bar display (F2), same follow and history behaviour.
- Configuration (`glow.yml`): `implicit_links` (default `true`; `false`
  disables the feature) (D6). The link-root convention itself is fixed
  in v1. (The `no_parent_dirname` key from the original D2/D6 design
  was removed with the orphan-level rule on Nov 28, 2026.)

## F1 — Link walking and following

### Link extraction and spans (shared with F2)

On each render, the pager builds the document's link table:

1. Parse the source with goldmark; collect `*ast.Link` nodes in document
   order. This yields inline, reference and autolink links (Q5), and by
   construction excludes images (`*ast.Image`). Explicit links never
   occur inside code spans or blocks — but those regions are still
   scanned for implicit links (F0), whose matches are merged into the
   same table; an implicit match overlapping an explicit link's text is
   dropped (D4). Final walk order is rendered document order, after span
   location.
2. For each link keep: text (plain), destination **as authored**, and kind
   (file / anchor / external) derived from the destination.
3. Locate spans in glamour's rendered output per ADR 0001: sequential,
   ANSI-aware search of the link texts in order, tolerant of the line break
   and indentation a wrap inserts; a wrapped link yields one span with
   several fragments (R2Q8). A link whose span is not found is excluded
   from the table (silently, v1).
4. Remove the appended ` destination` segment glamour emitted after each
   located link text (F2's text-side half). Bare `#anchor` links have no
   suffix to remove.

The link table is rebuilt on every re-render (resize, reload), and the
selection is preserved by link index when the table is identical.

### The walk (R2Q2, as amended by Paulo; positional amendment 2026-11-28)

The walk is **page-local** and **positional**. The selection never jumps
to an off-screen link. Each cursor key moves the selection to the
nearest visible link in that direction; a link's position is its first
fragment's (line, column):

- **↓** selects the visible link on the nearest line below the selected
  link's line; if several links share that line, the one whose column is
  nearest the selected link's column. **↑** mirrors it.
- **→** selects the next visible link to the right **on the same line**;
  if there is none, it does nothing. **←** mirrors it.
- **With no selection:** ↓ selects the first visible link, ↑ the last
  visible link; ←/→ do nothing.
- **↓/↑ with no visible link in that direction** line-scroll one line
  instead (the reading-flow falloff): repeated presses keep scrolling,
  and links entering the page become selectable as they appear. ←/→
  never scroll.
- Selection follows scrolling only in this sense: when the selected link's
  span leaves the page (by any scroll), the selection clears. *(Ada's
  default, flagged for review: the alternative — remembering the link and
  reselecting on return — fights the page-local rule.)*
- `j`/`k`, PgUp/PgDn, space, `u`/`d`, `g`/`G` and the mouse wheel scroll as
  in glow today (R2Q2). In a document with no links at all, ↑/↓ scroll
  lines, so the arrows are never dead (R2Q2).
- The selected link is drawn in reverse video across all its span
  fragments, over glamour's link styling (R2Q4) and over the underline
  every link carries at rest (F2). Selecting a link scrolls
  nothing by itself: by construction the selected link is always visible.

### Following (Q2, R2Q7)

Enter follows the selected link:

- **Relative file destination:** resolve against the current document's
  directory. If the file exists and is a markdown file (glow's extensions:
  `.md .mdown .mkdn .mkd .markdown`), open it in the pager and push
  history. A `#fragment` suffix also applies the anchor rule after opening.
  Missing file, or a non-markdown target: status-bar message, no
  navigation.
- **Anchor destination (`#slug`):** scroll so the heading with that slug
  (GitHub-style slugification of heading text) is at the top; push history.
  Unknown slug: status-bar message, no movement.
- **External (`http:`, `https:`, `mailto:`, any other scheme):** never
  fetched. Enter hands the destination to the OS opener (`open` /
  `xdg-open` / `start`). Failure to open: status-bar message.

### History (Q3)

- **shift+←** goes back, **shift+→** goes forward (plain ←/→ move the
  link selection positionally — see The walk; these replace the pager's
  original "← exits to listing"; esc keeps that meaning). The status bar
  carries a left-anchored hint after the logo: `⇧←/⇧→ history`.
- Entries record document path, scroll offset, and selected link index, so
  back restores the page as it was. Cap 100 entries; a new follow truncates
  the forward chain, as in a browser.
- Back from the oldest entry returns to the listing.

### Mouse (Paulo, 2026-11-28)

Mouse support is on by default in the TUI (the `mouse` config key, or
`--mouse=false`, disables it; upstream glow defaulted it off).

- The wheel scrolls the viewport. As with any scroll, a selection whose
  link leaves the page clears.
- Clicking a link follows it, exactly like Enter. Clicks elsewhere do
  nothing. (Some terminals — Windows Terminal via ConPTY — report a
  press with the motion bit set when the pointer moved to the cell
  first, and the event decoder classifies such a press as a motion
  event rather than a click; the pager therefore also treats a
  left-button motion event as a press, once per cell. The wheel is
  exempt from the motion bit, which is why scrolling worked in those
  terminals while clicks appeared dead.)

## F2 — Destination in the status bar

- The text-side half is F1 step 4: no URL appears in the rendered document.
  Links keep glamour's link styling (and its OSC 8 wrapping), and at rest
  every link additionally carries an **underline**, so a link is
  identifiable without being selected (Paulo, 2026-11-28). The underline
  is deliberately uncoloured: it was briefly grey via the SGR 58
  underline-colour sequence, but terminals without SGR 58 support can
  apply its `;5;` parameter on its own — the blink attribute — and the
  links flashed. The underline therefore takes the link text's colour.
  The selected link adds reverse video over the underline.
- While a link is selected, the status bar's note area shows
  `<index>/<total>  <destination as authored>` (R2Q5), e.g.
  `3/17  bible-books/genesis.md`. The scroll percentage stays. With no
  selection, the note area shows glow's original document note; the
  `⇧←/⇧→ history` hint by the logo is always present (F1).
- A destination longer than the bar is truncated from the left (the tail of
  a URL is the informative part), with a `…` marker. *(Ada's default,
  flagged for review.)*

## F3 — Centred column

- Column width = the configured `width`; **default 80**. In the TUI this
  replaces glow's "terminal width capped at 120" resolution (R2Q6).
  `glow.yml`, `--width`, and `GLOW_WIDTH` keep working with the same key.
- If the terminal is wider than the column, every rendered line is prefixed
  with a left margin of `(terminalWidth − columnWidth) / 2` spaces, capped
  at the configured `max-indent` (**default 50**; `--max-indent` / the
  `max-indent` key in `glow.yml`), prose having been wrapped by glamour at
  the column width. The status bar spans the full terminal width (it is
  chrome, not text). *(Status-bar width: Ada's default, flagged for
  review.)*
- If the terminal is narrower than the column, there is no margin and prose
  wraps at the terminal width, as today.
- **Code blocks:** never wrapped, never clipped at the column. A code
  line starts at the column's left edge (same margin prefix as prose)
  and runs right past the column edge if it is longer, clipped only by
  the terminal's right edge (Q6). No horizontal scrolling in v1.
  The shipped glowex glamour style sets code-block indent to match the
  text's left edge, so code and prose share one left edge.
  *Implementation note (Nov 28, 2026):* glamour v2 in fact applies its
  word wrap to code blocks too — the original "glamour does not wrap
  code" assumption was wrong, and wrapped code lines also overflowed
  the terminal and garbled the pager's frame. glowex therefore renders
  in segments: prose at the column width, fenced code blocks with
  wrapping disabled (natural width), and hard-clips every emitted line
  at the terminal width minus the margin, so no line ever exceeds the
  terminal. A link whose text lies beyond the clip cannot be located
  and is skipped, per the F1 rule. Two consequences in the link
  pipeline: implicit span search is bounded by the explicit spans
  around it (a clipped-away occurrence must not consume a later
  explicit link's text), and suffix stripping accepts glamour's
  URL-escaped, root-prefixed rendering of destinations with spaces.

## Commands

```
Build:  go build ./...
Test:   go test ./...
Run:    go run . <directory-or-file>
Lint:   go vet ./...   (plus the repo's existing Taskfile checks where runnable)
```

Go 1.26.7 toolchain (go.mod). Development in Ada's clone; test binary built
on lifthrasir into Paulo's checkout at `~/dev/glowex/glowex` (R2Q1).

## Project structure (changes against upstream glow)

```
ui/
  links.go        NEW: extraction, span location, suffix stripping
  implicit.go     NEW: section paths, link-root scan, implicit matching (F0)
  links_test.go   NEW: fixtures for extraction/spans
  implicit_test.go NEW: fixtures for section paths, path compression, matching
  walk_test.go    NEW: page-local walk state machine tests
  pager.go        selection state, arrow-key handling, follow, history hooks,
                  status-bar destination, margin prefixing
  ui.go           history stack lives on the top-level model (document chain)
GLOSSARY.md       NEW (this project's language)
docs/             NEW: this design + adr/
```

Everything else is upstream glow, untouched (Q7).

## Testing strategy

- **Unit — extraction/spans:** fixtures covering inline, reference and
  autolink links; an anchor link (no suffix); duplicate texts with
  different destinations (order rule); a link text that wraps; a fenced
  code block and a code span containing `[x](y)` (not links); an image
  (not a link); a link whose destination glamour would not append.
- **Unit — implicit links:** fixtures over a synthetic directory tree:
  section-path construction (nested headings, preamble, skipped levels
  compressed away); candidate sets per section; matching
  (case sensitivity, word boundaries against box-drawing characters,
  longest-wins); matches inside a fenced code block; no match inside an
  inline code span, a heading, or an explicit link's text; the same string
  linked in one section and plain in another.
- **Unit — walk:** the page-local, positional rules of F1 as a state
  machine over synthetic link tables and viewports: first selection,
  directional moves (nearest below/above, same-line right/left, no-move
  at a line's end), boundary scroll, selection clearing off-page,
  no-link documents.
- **Unit — history:** push/back/forward/truncate/cap, restore of scroll
  and selection.
- **Manual/PTY:** build, run against an interlinked corpus (the mdh
  `bible-books.md` set serves: many file links plus a wide box diagram for
  F3's code/verbatim behaviour), walk it end to end, follow, go back,
  resize the terminal mid-document.

## Boundaries

- **Always:** build and test before every commit; keep the diff against
  upstream glow reviewable (features isolated in `links.go` plus surgical
  pager changes); update this design before changing settled behaviour.
- **Ask first:** any new dependency beyond goldmark (already a transitive
  dependency of glamour); vendoring glamour (reverses ADR 0001); changing
  a behaviour settled in the grilling rounds.
- **Never:** remove or disable an upstream glow feature; fetch remote
  content when following a link; wrap a code line.

## Success criteria

1. In the pager, the cursor keys move the selection between the visible
   links of a test corpus positionally (nearest link in the pressed
   direction; →/← stay on the line), underlined at rest and
   reverse-video highlighted when selected, never selecting an
   off-screen link; with no link below on the page, ↓ scrolls one line.
2. No rendered document shows a URL after link text; with a link selected,
   the status bar shows `i/n` and the as-authored destination.
3. Enter on a relative link opens the target document; shift+← returns
   to the previous document at its prior scroll and selection; shift+→
   goes forward again. Enter on a missing target changes nothing and
   shows a message.
4. On a 120-column terminal with default config, prose wraps at 80 and the
   column is centred (20-space margins: (120−80)/2);
   a 100-char code line starts at the prose left edge, unwrapped, clipped
   at the terminal edge.
5. `go test ./...` passes, including the new fixture suites; upstream
   glow's own tests still pass unmodified.
6. In `bible-books.md`, every `Jeremiah` inside the "Books of the Bible"
   section — including inside the box-diagram code block — is a walkable
   link to `bible-books/Books of the Bible/Jeremiah.md`, and a `Jeremiah`
   outside that section is plain text. An H2 section with no H1 parent
   resolves its files through the compressed path — the H2's own
   directory directly under the link root.

## Open questions

None blocking. Three Ada defaults are flagged inline for Paulo's review:
selection clearing when a link scrolls off-page (F1), left-truncation of
long destinations (F2), full-width status bar under a centred column (F3).
