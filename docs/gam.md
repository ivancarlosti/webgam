# GAM

webgam never talks to Google itself: it prepares an environment, runs the GAM
binary and captures what comes back. Everything GAM needs lives in one mounted
folder.

## The mounted folder

`GAM_CONFIG_DIR` (default `/data/gam`, mounted from the repository's `gam/`
folder) is the only writable state:

```
/data/gam/                     GAMCFGDIR and HOME
├── gam.cfg                    one [section] per project, plus [DEFAULT]
├── projects/
│   └── <slug>/
│       ├── client_secrets.json    OAuth client (uploaded by the operator)
│       ├── oauth2.txt             OAuth token, written by GAM
│       ├── oauth2service.json     service-account key (alternative to OAuth)
│       └── work/                  GAM working directory, created on demand
├── cache/                     GAM cache
└── tmp/                       TMPDIR handed to every run
```

The folder is created on start if missing. Nothing from it is baked into the
image, and `.dockerignore` keeps it out of the build context.

## gam.cfg

webgam edits `gam.cfg` while preserving every line it does not have to touch:
comments, ordering and unknown keys survive a save. It only ever writes
`config_dir`, `admin_email`, `customer_id` (per section) and the two headless
defaults `no_browser` / `no_update_check` (in `[DEFAULT]`).

```ini
[acme]
config_dir = projects/acme
admin_email = admin@acme.example
customer_id = C01abcd2e

[DEFAULT]
no_browser = true
no_update_check = true
```

- The section name is the slug, lowercased (`projects/acme` → `[acme]`).
- `config_dir` is stored relative to the mount so the folder can move. Absolute
  values are accepted, but a path that resolves outside `GAM_CONFIG_DIR` is
  rejected — the console cannot be used to read or write elsewhere.
- Slugs are `[a-z0-9][a-z0-9_-]{0,31}`; anything else is slugified or refused.
- The listing rescans the folder on every request. A section without a folder is
  reported as **missing**, a folder without a section as **unmanaged** (adoptable
  with one click). Neither can be used for a run.

### Where the path on the project page comes from

`config_dir` is **not a console setting** — there is no field for it in Settings,
and the `projects.config_dir` column in the database is only a mirror refreshed
by every listing, never the source of truth. The project page shows what
`gam.cfg` says, resolved against the mount (`internal/gam/paths.go`):

| `config_dir` in the section | Resolved folder |
| --- | --- |
| key absent or empty | `<GAM_CONFIG_DIR>/projects/<slug>` — the default |
| relative, e.g. `projects/acme` | `<GAM_CONFIG_DIR>/projects/acme` |
| absolute, e.g. `/data/gam/acme` | used verbatim, but it must stay inside `GAM_CONFIG_DIR` |

Three consequences people trip over:

- the value must be the **project's own folder**, not the `projects` parent — the
  three credential files are looked up directly inside it, so
  `config_dir = /data/gam/projects` looks for `/data/gam/projects/oauth2.txt`;
- a `config_dir` under `[DEFAULT]` is ignored: only the per-section key is read;
- the mirror is only read back for a section that disappeared, which is exactly
  when the page shows the old path next to the *missing* warning.

A path that is not refreshed after editing `gam.cfg` means the container is
reading a different file than the one you edited — check the copy it actually
sees:

```bash
docker compose exec webgam cat /data/gam/gam.cfg
```

## Deleting a project

`DELETE /api/projects/:slug` removes a project nobody needs any more. It must be
**disabled** first (`project_enabled`, 409) and must not have a run in flight
(`project_busy`, 409): a live process still holds the section and the credential
files.

The order of the writes is deliberate. The `[section]` is removed from `gam.cfg`
and saved first, then the cached row is deleted:

- a crash in between leaves a **missing** row — the listing shows it and a second
  delete finishes the job;
- the reverse order would leave a section pointing at a folder the console had
  already forgotten.

The folder is kept unless the caller sends `{"delete_files":true}`. The purge is
refused for anything the layout depends on — the mount root, `projects/`,
`cache/`, `tmp/`, `gam.cfg` and any path outside `GAM_CONFIG_DIR`. Run history
and audit rows stay, because deleting a project is not deleting its evidence;
the audit trail records `project.delete`.

## Credentials

| File | Role |
| --- | --- |
| `client_secrets.json` | OAuth client download; the basis for the authorisation flow. |
| `oauth2.txt` | The OAuth token GAM writes after authorisation; renewable, and the usual file in production. |
| `oauth2service.json` | Service-account key with domain-wide delegation; no interactive step, but the scopes have to be granted in the Admin console. |

Uploads go through `PUT /api/projects/:slug/credentials/:kind`, are capped at
1 MiB and stored `0600`. A project needs `oauth2.txt` **or**
`oauth2service.json` before it can run anything: without one, runs fail with
`the project has no oauth2service.json or oauth2.txt`.

Verify (`POST /api/projects/:slug/verify`) runs `gam info domain` with the
credential files pinned and returns the raw output, which is the fastest way to
tell a wrong credential from a wrong section from a blocked network.

## Environment of a run

Every process gets a curated environment. The variables that decide *what* GAM
talks to are removed from the parent environment and set by the server, so a
caller can never point a run at another section or another credential:

```
GAMCFGDIR=/data/gam            GAMUSERCONFIGDIR=/data/gam
HOME=/data/gam                 TMPDIR=/data/gam/tmp
GAMCFGSECTION=<slug>           OAUTHFILE=<project>/oauth2.txt
OAUTHSERVICEFILE=<project>/oauth2service.json
TERM=dumb NO_COLOR=1 LANG=C.UTF-8 TZ=UTC
```

## Preprogrammed actions

The Actions page (`/actions/<project>`) offers the recipes operators used to type
by hand, ported from the PowerShell console in `ivancarlosti/saasadmin`
(`lib/GoogleWorkspace.ps1`) to GAM 7. They live in
`internal/services/actions_catalog.go` as **data** — an argv per step, a delay, a
capture — and are rendered per project; no recipe has its own Go code path.

| Action | Category | Steps |
| --- | --- | --- |
| `inspect-user` | inspect | `info user`, `show calendars`, `show delegates` |
| `inspect-drive` | inspect | `user ... show filelist` |
| `inspect-domain` | inspect | `info domain`, `print groups`, `print ous`, `print licenses` |
| `list-users-groups` | inspect | `print users fields primaryEmail,fullname`, `print groups fields email,name` |
| `add-user-to-group` | groups | `update group ... add member`, `info group` |
| `offboard-user` | groups | `user ... delete groups`, `update group ... add member`, `info group` |
| `move-drive-shared` | drive | `user ... move drivefile root shareddriveparentid ... mergewithparent`, `print shareddrives` |
| `move-drive-new-shared` | drive | `create shareddrive ... returnidonly` (captured), pause, `move drivefile`, `print shareddriveacls` |
| `transfer-drive` | drive | `user ... transfer drive`, `show filelist` |
| `transfer-calendars` | calendars | `show calendars`, `calendars ... transfer ownership`, `show settings` |
| `add-delegate` | gmail | `user ... delegate to`, `show delegates` |
| `remove-delegate` | gmail | `user ... delete delegate`, `show delegates` |

### The directory behind the parameter pickers

The Actions page suggests addresses instead of asking operators to remember
them. `GET /api/projects/:slug/directory` runs the same two listings as
`list-users-groups` and returns `users` and `groups`, each an array of
`{email, name}`:

- both commands are `print`, and `printDirectory` runs them through
  `gam.Validate(argv, false)` first, so the endpoint stays usable while
  `GAM_ALLOW_RAW_COMMANDS` is false;
- the answer is cached per project for five minutes; `?refresh=1` (the refresh
  button) bypasses the cache;
- each command is capped at `min(GAM_TIMEOUT_SECONDS, 2m)`, an 8 MiB stdout
  buffer and 20 000 parsed rows. `truncated: true` tells the page that the list
  is incomplete; the inputs still accept a typed address;
- when one of the two commands fails the other list is returned, with the
  failure in `error`, so a group-only problem never hides the users;
- `parseDirectoryCSV` finds the address by value rather than by column, skips
  duplicates case-insensitively and sorts by address. A leading progress line, a
  different header order or a single-column listing all parse.

The SPA renders one `<datalist>` per kind and shares it across every card, so a
large directory costs two option lists instead of one per action. Without a
directory the parameters are plain text fields, exactly as before.

### Why the Drive listing is its own recipe

`show filelist` is the only step whose output grows with the account: a mailbox
with 100 000 files prints 100 000 lines and takes minutes. Keeping it next to
`info user` meant the whole account check ran under one timeout and could not be
repeated cheaply. `inspect-drive` therefore has its own 300 s minimum, while
`inspect-user` dropped back to 120 s. The console is built for the difference:
the server coalesces the output into one SSE frame per 60 ms and the pane keeps
only the newest 160 000 characters (see [api.md](api.md#streaming)).

### Placeholders

| Placeholder | Value |
| --- | --- |
| `{{param}}` | one validated parameter: an address (email, user or group), a Drive ID, a calendar ID or free text |
| `{{user.local}}` / `{{user.domain}}` | the two halves of the `user` parameter |
| `{{stamp}}` | UTC `20060102-150405`, for names that must be unique |
| `{{captured.<name>}}` | a value scraped from an earlier step's stdout |

One argv element per token and never a shell: a parameter value is never
re-parsed, so a quote or a `;` stays data. Every step goes through the same
command guard as a typed command, and a `{{captured.x}}` that was never captured
aborts the step instead of reaching GAM as a literal.

### Steps, delays and capture

- A recipe is **one run** with one `GAM_TIMEOUT_SECONDS` budget, delays included.
  `min_timeout_seconds` is published per recipe and the UI warns when the
  configured timeout is below it.
- `move-drive-new-shared` is the only recipe with a capture: it reads the new
  Shared Drive ID from `gam create shareddrive ... returnidonly` and feeds it to
  the move. If the output has no drive ID the run stops **before** touching any
  ACL and tells the operator to create the drive by hand and use
  `move-drive-shared`.
- Steps marked `ContinueOnError` are the read-only reports: they keep going after
  a failure so the transcript stays complete. The run is still reported as
  failed — a failed step is never silent.
- GAM never prompts here. Every mutating verb carries its own flag, so no step
  waits for input that cannot arrive.

### Strict mode

`requires_raw` is computed with `gam.RequiresRaw`, the guard itself, so the
catalogue cannot drift from the runner: a recipe that needs
`GAM_ALLOW_RAW_COMMANDS=true` is listed as unavailable (`action_blocked`, 409)
instead of half-running. The inspection recipes work in strict mode; everything
that changes Google Workspace data does not.

### GAM 7 verbs

`shareddrive`, `shareddriveparentid`, `shareddriveacls` and `print shareddrives`
are the GAM 7 spellings; the GAM 6 `teamdrive*` names are gone from the binary
the image installs (`v7.11.1`). `gam user <user> move drivefile root
shareddriveparentid <id> mergewithparent` is the documented way to move My Drive
into a Shared Drive: the Drive API cannot move a folder between the two, so GAM
copies it and re-parents the content.

## Command guard

argv is built without a shell: `gam.Split` does the quoting itself, so no
globbing, expansion or substitution ever reaches a process.

- At most 128 tokens, each at most 1024 characters, valid UTF-8, no control
  characters and never empty.
- The first token must be a GAM command, not an option (no leading `-`).
  `select` is refused (the section is pinned through `GAMCFGSECTION`) and so is
  `config ... save` (it would rewrite `gam.cfg` behind the editor's back).
- With `GAM_ALLOW_RAW_COMMANDS=true` (default) any other argv is accepted.
- With `GAM_ALLOW_RAW_COMMANDS=false` the first token must be one of `print`,
  `info`, `show`, `get`, `version`, `oauthinfo`, `whatis`, `check`, `user`,
  `users`, `group`, `groups`, `ou`, `org`, `orgs`, `alias`, `domain`, `domains`,
  `license`, `licenses`, `calendar`, `drive`, `gmail`, `chrome`, `mobile`,
  `report`, `reports`, and no token may be one of the destructive verbs
  (`delete`, `remove`, `purge`, `wipe`, `empty`, `clear`, `reset`, `rename`,
  `suspend`, `unsuspend`, `archive`, `transfer`, `move`, `update`, `create`,
  `add`, `change`, `modify`, `set`, `unset`, `disable`, `enable`, `delegate` —
  `show delegates` uses a different token and stays allowed).

Strict mode is a safety net against a mistyped destructive command, not a
sandbox: with `true` an operator can do anything the GAM account can.

## Execution, output and limits

- stdout goes through a PTY, so GAM never switches to block buffering and
  prompts appear immediately; stderr is a separate pipe.
- ANSI colour, cursor moves and progress bars are stripped before the browser
  sees them.
- Output is kept in memory as it streams, up to `GAM_MAX_OUTPUT_BYTES` per
  stream — the *most recent* bytes, because the error at the end is what
  matters. Beyond the limit the run is flagged `truncated`.
- Each execution is bounded by `GAM_TIMEOUT_SECONDS`; a preprogrammed action
  spends that one budget across all of its steps, delays included. Cancelling
  sends SIGTERM to the whole process group and SIGKILL five seconds later,
  because GAM's bootloader forks.
- `GAM_MAX_CONCURRENT_RUNS` is a global budget: a project may have at most one
  run at a time (`409 project_busy` otherwise), and a run that finds no free
  global slot stays `queued`, retrying every 200 ms until a slot frees up.

## The binary

`GAM_BIN` > `/opt/gam/current/gam` > `/opt/gam/gam` > `gam` from `PATH`. The
image installs a pinned release: `scripts/gamfetch.py` resolves it through the
GitHub API, verifies the published sha256 digest, unpacks it under
`/opt/gam/<version>` and smoke-tests `gam version` before the image is allowed
to ship. Pin a release with
`docker build --build-arg GAM_VERSION=v7.11.1`, or point `GAM_BIN` at a binary
you maintain yourself (for example a newer GAM mounted into the container).
