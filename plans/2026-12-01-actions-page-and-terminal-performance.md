# Actions page and terminal performance

## Context

Three problems met in the same place.

1. **The recipes had no home.** `ProjectDetailView.vue` carried the project
   form, the credential table, the verify pane, the danger zone **and** every
   preprogrammed recipe with its own form, run button and output pane. It was
   the longest view in the SPA and the only one that mixed a settings form with
   an execution console.

2. **A large `show filelist` froze the browser.** `internal/gam/runner.go`
   emits one run event per PTY read, so the run producer wrote one
   `json.Marshal` and one SSE frame per read; nothing capped the *streamed*
   output (`GAM_MAX_OUTPUT_BYTES` caps the *stored* buffer, 256 KB by default).
   On the client every event was pushed into a `ref` array and
   `TerminalPanel.vue` forced `scrollTop = scrollHeight` on each change. A run
   printing thousands of lines per second therefore produced an unbounded DOM
   and an O(n²) render loop: the tab stopped responding until the run ended.

3. **The heavy step poisoned the light recipe.** `inspect-user` bundled
   `info user`, `show calendars`, `show filelist` and `show delegates`. The Drive
   listing is minutes of output on a large account, so the whole account check
   inherited that cost and a 120 s minimum that was often not enough.

## Goal

- A dedicated **Actions** page at `/actions/:slug?`, linked from the sidebar
  below Projects, where a project is chosen once and the recipes are run.
- The project page keeps the link, not the recipes.
- `show filelist` on a big drive stays responsive, the pane stops following once
  the reader scrolls up, and a notice explains that older output was dropped.
- `inspect-user` is cheap again; the Drive listing gets its own recipe and its
  own timeout.
- The Actions cards and the About page get a layout that does not depend on
  inline styles and works in RTL.

## Steps

1. **Bound the client.** `web/src/lib/terminal.ts` gains
   `createTerminalOutput()`: chunks are queued, published once per 120 ms in a
   single `shallowRef` assignment, and the window keeps whole lines up to
   160 000 characters / 1 200 segments, cutting the head of an oversized line at
   the next newline. It exposes `append`, `replace`, `flush`, `reset`,
   `dispose` and a `trimmed` flag. `ConsoleView`, `RunDetailView`,
   `ProjectDetailView` (verify) and the new `ActionsView` all use it.
2. **Make the pane honest.** `TerminalPanel.vue` follows the output only while
   the reader is within 24 px of the bottom; otherwise it shows a
   "Follow output" button that jumps to the tail and re-pins.
3. **Coalesce on the server.** `run.chunk` buffers into `pendingOut`/`pendingErr`
   and arms one `time.AfterFunc` per run; `flushPendingLocked` publishes at most
   one `stdout` and one `stderr` event per 60 ms. `meta`, the start `status` and
   `settle` flush first, so the transcript keeps its order and `end` is still the
   last frame. `emit` was split into `emit` + `emitLocked`; sequence, replay and
   `?since=` semantics are untouched.
4. **Split the recipe.** `inspect-user` = `info user`, `show calendars`,
   `show delegates` (120 s minimum). New `inspect-drive` = `user ... show
   filelist`, category `inspect`, 300 s minimum.
5. **Add the page.** `ActionsView.vue` (project picker, grouped cards, one
   output pane, cancel and "open run" links), route `actions` with an optional
   slug, sidebar entry and page title. `ProjectDetailView.vue` loses ~150 lines
   and gains a card linking to `/actions/<slug>`.
6. **Redesign the cards.** `.actions-grid`, `.action-card`, `.action-head`,
   `.action-badges`, `.action-steps` (collapsed `<details>`), `.action-params`,
   `.action-foot`; `.section-head`, `.kv` and `.terminal-wrap`/`.terminal-follow`
   for the About page and the pane. Logical properties only, no inline `style`.
7. **Translate the chrome.** Nine keys × seven locales (`nav.actions`,
   `actions.project`, `actions.steps`, `actions.open`, `actions.openHint`,
   `actions.viewRun`, `actions.outputTrimmed`, `actions.unknownProject`,
   `common.followOutput`). Recipe text stays English per `docs/i18n.md`.
8. **Test and document.** `runs_stream_test.go` (coalescing, ordering, stderr,
   timer, empty flush), `TestDriveListingIsItsOwnRecipe`, plus `docs/gam.md`,
   `docs/api.md`, `docs/testing.md`, `docs/i18n.md`, `docs/security.md`.

## Risks

- **Ordering.** Output that arrives while a `meta` line is being written could
  overtake it. Mitigated by flushing under the same mutex before every `meta`,
  `status` and `end` event, and asserted by `TestMetaFlushesPendingOutputFirst`.
- **A timer that outlives its run.** `flushPendingLocked` stops and clears the
  timer, and a callback that already fired only sees an empty buffer. The run
  struct is also released after `settle`, so a stray callback holds nothing but
  a mutex.
- **Losing output the operator wanted.** The pane keeps 160 000 characters; the
  full transcript is always in the stored run, and the trim notice links to it.
- **Two recipes to remember.** Operators used to run one account check; they now
  may need `inspect-drive` as well. Accepted: the alternative was a single
  recipe that could take minutes and time out mid-way.
- **`/actions` without a slug.** The page falls back to the first project and
  rewrites the URL, so a bare sidebar click still lands on something runnable.
