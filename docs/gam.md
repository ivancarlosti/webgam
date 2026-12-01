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
  `add`, `change`, `modify`, `set`, `unset`, `disable`, `enable`).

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
- Each execution is bounded by `GAM_TIMEOUT_SECONDS`; cancelling sends SIGTERM
  to the whole process group and SIGKILL five seconds later, because GAM's
  bootloader forks.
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
