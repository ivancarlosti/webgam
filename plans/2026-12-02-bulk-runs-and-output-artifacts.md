# Bulk runs and output artifacts

## Context

`webgam` runs GAM behind a small in-memory state machine: every chunk of output
is kept in a ring buffer (`GAM_MAX_OUTPUT_BYTES`, 256 KiB by default), the
transcript is written to the `runs` row when the run settles, and one project can
only run one command at a time (a `sync.Mutex` per slug). The event history used
for SSE replay is a fixed constant (`maxEventHistory = 8192`), and the timeout
can only be raised by restarting the server.

That is a good fit for interactive administration and a bad fit for the
high-volume jobs the API is now asked to do:

| Need | Today |
| --- | --- |
| Keep the full CSV of a 400k-user export | impossible, the ring buffer drops the head |
| Download the output of a finished run | impossible, only the truncated transcript exists |
| Run 50 commands for the same project | one at a time, 409 `project_busy` |
| Long jobs (hours) | `gam_timeout_seconds` capped at 7200, settable only by an operator |
| Reconnect to a long run mid-stream | replay comes from memory only |
| See progress of a long run | no counters, only the last buffered bytes |

## Goal

Extend the run model without changing the existing contract:

- **R1** file based artifacts: `runs/<id>/{stdout.log,stderr.log,events.jsonl,tmp/}`
  under `GAM_CONFIG_DIR`, spooled while GAM runs, with their own byte budget.
- **R2** authenticated download of an artifact (`GET /runs/:id/output`) with
  `Range` support and a bounded window.
- **R3** per-run `timeout_seconds` (clamped to a configurable ceiling) and
  `max_output_bytes` (clamped to the artifact budget).
- **R4** `GAM_PROJECT_MAX_CONCURRENT_RUNS` runs per project, global budget kept.
- **R5** batch endpoint: N commands queued for one project, background pool,
  `stop_on_error`, cancel and retry.
- **R6** lossless SSE resume: the event log is appended to disk and replayed
  after the memory window is gone.
- **R7** progress fields on the run: byte/line counters, `last_output_at`,
  `output_truncated` (memory) vs `output_complete` (artifact).
- **R8** `GET /projects/:slug/limits` so a client can plan a run beforehand.

## Design decisions

- **D1 two independent budgets.** The ring buffer stays at
  `gam_max_output_bytes` (256 KiB) because it feeds the JSON payload of the
  console. The artifact has its own budget, `GAM_RUN_OUTPUT_MAX_BYTES`
  (256 MiB default, `0` disables the artifacts and keeps today's behaviour).
  `output_truncated` means "the transcript lost bytes", `output_complete` means
  "the artifact holds everything GAM wrote". The legacy `truncated` flag keeps
  its old meaning.
- **D2 artifacts live under the mounted folder**, next to the GAM
  configuration, so an operator can rsync or inspect them without a database or
  an API client: `GAM_CONFIG_DIR/runs/<id>/`. Files are `0640`, folders `0750`,
  and the paths are built from the numeric run id only.
- **D3 concurrency is a counter, not a mutex.** The per-project lock becomes
  `map[string]int` guarded by the existing `Runs.mu`, the limit is read at every
  attempt (like the global gate), and `409 project_busy` survives with a message
  that names the limit.
- **D4 a batch is data plus a pool.** `batches`/`batch_items` rows make the
  batch observable and retryable; the worker pool is in memory, bounded by
  `min(requested, per-project, global)`, and a `project_busy` answer is retried
  with a 500 ms backoff instead of failing the item.
- **D5 replay from disk only when needed.** `events.jsonl` is appended inside
  `emitLocked`; `Stream` uses the memory path while `since` is inside the
  window, and otherwise subscribes first and replays the file, so a reconnecting
  client sees every event exactly once.
- **D6 the API is additive.** No existing field, route or setting changes
  meaning. `gam_timeout_seconds` keeps its name and its 7200 default; only its
  upper bound moves to `GAM_RUN_TIMEOUT_MAX` (14400).

## Steps

0. `plans/2026-12-02-bulk-runs-and-output-artifacts.md` (this file).
1. Config: `GAM_PROJECT_MAX_CONCURRENT_RUNS`, `GAM_RUN_TIMEOUT_MAX`,
   `GAM_RUN_OUTPUT_MAX_BYTES`, `GAM_RUN_REPLAY_EVENTS`, `GAM_BATCH_MAX_ITEMS`;
   `reader.size`; validation and tests.
2. `gam.Paths`: `RunsDir`, `RunDir`, `RunStdoutPath`, `RunStderrPath`,
   `RunEventsPath`, `RunTempDir`, `EnsureRunDir`; `EnvOptions.TempDir`;
   `pinned` also pins `TMPDIR`/`HOME`/`TERM`/`NO_COLOR`/`LANG`/`TZ` so the
   per-run scratch folder actually wins.
3. Models: `Run` progress fields, `Batch`/`BatchItem`, batch statuses,
   `AutoMigrate`.
4. Settings: the new caps, `Limits()` view.
5. `services/run_artifact.go`: the spool (byte cap, append, event log, close).
6. `services/runs.go`: `StartInput.TimeoutSeconds/MaxOutputBytes/BatchID`,
   gates, artifact wiring, progress counters, `Wait`, `Prune` with folders.
7. `services/runs_stream.go`: view fields, `Stream` with disk replay.
8. `services/runs_output.go`: `Output` (artifact or buffer fallback).
9. `services/batches.go`: create/get/cancel/retry/recover, worker pool.
10. HTTP: `GET /runs/:id/output`, `GET /projects/:slug/limits`,
    `GET|POST /projects/:slug/batches`, `GET /batches/:id`,
    `POST /batches/:id/cancel`, `POST /batches/:id/retry` (+ `/api/v1`).
11. `cmd/webgam/main.go`: wire the batches service, recover interrupted
    batches, log the effective caps.
12. `projects_delete.go`: artifacts belong to the project when `delete_files`
    is set; `runs` joins the folders a purge must never touch.
13. Tests: paths, artifact, output window, batch scheduler, config bounds,
    output query parsing.
14. Docs: `api.md`, `configuration.md`, `database.md`, `gam.md`, `setup.md`,
    `security.md`, `testing.md`, `docker/.env.example`, `README.md`,
    `web/src/lib/api.ts`.

## Outcome

Implemented as planned, with five changes the end-to-end smoke test forced:

1. **The event log has its own budget** (1 MiB floor, 32 MiB ceiling) instead of
   sharing the output budget. A coalesced frame of a chatty command is up to
   32 KiB, so a run whose output budget was 32 KiB could not persist any stdout
   event at all and the replay silently lost them.
2. **One SSE frame carries at most 32 KiB** (`takeFrame`), so an event always
   fits in the smallest event log and the browser never has to paint a whole
   export in one frame.
3. **The synthesized `snapshot` of a stored run keeps no sequence** and the
   `end` frame continues the log, so the SSE id a client stores never rewinds —
   and, because the snapshot has no sequence, the SPA's
   `sequence <= lastSeen` filter does not drop the replayed events behind it.
4. **`Runs.Wait` reads the final state with `context.WithoutCancel`**: a
   canceled wait still reports what the run actually did, otherwise every
   canceled batch item was recorded as failed with "the wait ended".
5. **`Batches.Cancel` waits for its pool to drain** (10 s grace) before it
   settles the remaining items, and the batch status is derived from the items:
   a batch that already had a failure stays `failed` when the operator stops it.

Verified end to end against a real MariaDB and a stub `gam`:
`runs/<id>/{stdout.log,stderr.log,events.jsonl}` written with 0640/0750,
`output_complete` false at the budget and true with room, download with
`Content-Range: bytes 100-199/32768`, the full artifact replayed over SSE from
`since=0` after the memory window (4 events) had dropped it, `409 project_busy`
at one run per project, a batch of three commands deriving `succeeded`, a batch
with `stop_on_error` leaving the rest queued and failing, `retry` requeueing
them, `cancel` turning every item `canceled` without a bogus failure, and a
`SIGKILL` of the server turning a running batch `interrupted`.

## Risks

- **GAM shares state inside a project.** `GAMCFGDIR/cache` and, for
  `oauth2.txt` projects, the refresh token write are not safe under concurrent
  processes. Hence the default `GAM_PROJECT_MAX_CONCURRENT_RUNS=1` and the
  service-account recommendation in the docs.
- **Disk growth.** The artifact budget is per run; a batch of 100 runs can fill
  the volume. `retention_days` prunes rows *and* folders, and the docs give the
  `du` command to watch it.
- **Losing the per-project mutex** could expose a project to two processes where
  today it cannot happen. Mitigated by the default of 1 and by keeping the
  counter check inside the same lock as the limit read.
- **Replay ordering.** Subscribing before reading the file can deliver an event
  twice; the sequence filter removes the duplicate, at the cost of one
  comparison per event.
- **Migration.** New columns are nullable/defaulted, so an old database
  migrates in place and an old binary ignores the new tables.
