# GAM integration

## The multi-project model

GAM stores its configuration in one INI file, `gam.cfg`, divided into sections.
`webgam` maps one Google Workspace project to one section:

```
/data/gam/gam.cfg                  shared file, one [section] per project
/data/gam/projects/<slug>/config/  that section's config_dir
    client_secrets.json            OAuth client (interactive consent)
    oauth2.txt                     the refresh token GAM writes
    oauth2service.json             service-account key
/data/gam/projects/<slug>/work/    working directory of every run
/data/gam/installs/<version>/      runtime GAM trees (optional)
/data/gam/current -> installs/...  active runtime tree (optional)
/data/gam/cache/                   GAM's discovery cache
/data/gam/downloads/               GAM's drive_dir
```

Everything below `/data/gam` is owned by UID 10001 and mode `0700`. Docker never
changes the owner of data already in a volume, so the image entrypoint (or the
compose `data-init` service) hands a volume owned by another UID to 10001 before
the application starts.

The section carries:

```ini
[acme]
config_dir = '/data/gam/projects/acme/config'
oauth2file = '/data/gam/projects/acme/config/oauth2.txt'
oauth2servicefile = '/data/gam/projects/acme/config/oauth2service.json'
drive_dir = '/data/gam/projects/acme/work'
no_browser = true
admin_email = 'admin@acme.test'
```

`gam.cfg` is edited by a comment-preserving parser (`internal/gam/cfg.go`): only
the requested key changes; comments, unknown keys and every other section stay
byte for byte. Writes go through a temporary file and a rename, so a crash cannot
leave a half-written config that would break every project at once.

The `DEFAULT` section gets `no_browser`, `no_update_check`, `no_short_urls`,
`cache_dir` and `drive_dir` at boot.

## How a run is pinned

Every invocation receives an environment built by `Paths.GamEnv`:

| Variable | Value |
|---|---|
| `GAMCFGDIR` | `/data/gam` |
| `GAMCFGSECTION` | the project slug |
| `GAMUSERCONFIGDIR` | the project's `config_dir` |
| `OAUTHFILE` / `OAUTHSERVICEFILE` | absolute paths in that `config_dir` |
| `HOME` | `/data/gam` |
| `TMPDIR` | `/data/gam/tmp` |
| `PYTHONUNBUFFERED`, `TERM=dumb`, `NO_COLOR`, `TZ=UTC` | stable output |

Every inherited `GAM*`, `OAUTHFILE` and `OAUTHSERVICEFILE` is dropped first, so a
stray variable can never point the runner at another project. Because
`GAMCFGSECTION` is set, GAM itself refuses a command that tries to `select`
another section.

## The guard

`gam.ValidateArgv` rejects:

- `select …` — would escape the pinned section;
- `config … save` — would rewrite the shared `gam.cfg` with one section;
- empty arguments and control characters.

With `GAM_ALLOW_RAW_COMMANDS=false` only `version`, `print`, `info`, `show`,
`report(s)`, `check`, `whatis` and `oauthinfo` are accepted.

The console splits the typed line itself (quotes and backslashes, no expansion,
no redirection) and never invokes a shell.

## The runner

- stdout goes through a PTY (GAM never switches to block buffering and prompts
  appear immediately) and stderr through a separate pipe.
- Chunks are normalised (ANSI escapes and NUL bytes removed, CRLF → LF) and
  broadcast over SSE while being appended to a capped buffer.
- The process runs in its own session/process group; cancel sends SIGTERM to the
  whole group and SIGKILL five seconds later.
- One command per project at a time (GAM refreshes `oauth2.txt` in place) and a
  global cap of `GAM_MAX_CONCURRENT_RUNS`.
- Timeouts come from the settings page (console vs interactive).
- Output is capped by `GAM_MAX_OUTPUT_KB`; the run records `output_bytes` and
  `truncated`.

## Authentication options

- **Service account** (`oauth2service.json` + `admin_email`): recommended for a
  server. GAM impersonates the admin through domain-wide delegation.
- **OAuth** (`client_secrets.json`, then `oauth2.txt`): the first command opens a
  consent flow. With `no_browser=true` GAM prints the URL; the operator pastes it
  into a browser and types the code into the console's input box. The transcript
  (including the one-time code) is stored in the run output, so retention applies.

Verification (`POST /api/projects/:slug/verify`) runs `gam version` with the
section pinned, checks the exit code and confirms the `Section:` line GAM prints
matches the project. A mismatch is reported as an error.

## Bootstrap

At boot `webgam` ensures the directory skeleton, runs
`gam select default verify` when `gam.cfg` is missing (GAM writes it), and then
writes the `DEFAULT` keys above. A missing GAM binary is not fatal: the instance
starts and the GAM page offers to install one.
