# The `gam` folder

This folder is bind-mounted into the container at `/data/gam` and is the only
place where Google credentials live. Nothing here is committed: `.gitignore`
keeps this README (and `.gitkeep`) and ignores everything else, and
`.dockerignore` keeps the whole folder out of the image build context.

## Layout

```
gam/
├── gam.cfg                       # GAM's own configuration, one [section] per project
└── projects/
    └── <slug>/                   # e.g. projects/acme
        ├── client_secrets.json   # OAuth client  (you drop it here)
        ├── oauth2.txt            # created by `gam oauth create` / the UI verify flow
        ├── oauth2service.json    # service account key (alternative to OAuth)
        └── work/                 # GAM working directory (created on demand)
```

`gam.cfg` is managed by GAM itself; `webgam` keeps the comments intact and only
touches `config_dir`, `oauth2file`, `oauth2servicefile` and the two headless
defaults (`no_browser`, `no_update_check`).

A minimal section for one project:

```ini
[acme]
config_dir = /data/gam/projects/acme
admin_email = admin@acme.example
customer_id = C01abcd2e
```

`config_dir` may be relative to `/data/gam`; a value that resolves outside the
mounted folder is rejected by the server.

## First run

```bash
mkdir -p gam/projects/acme
# copy client_secrets.json (OAuth) or oauth2service.json (service account)
docker compose -f docker/docker-compose.yml up -d
```

Then open the UI: the folder is scanned on every project listing, so a project
appears as soon as its section exists. Folders without a section are offered as
"unmanaged" and can be adopted with one click.

## Permissions

The container starts as root, hands this folder to UID 10001 (`WEBGAM_CHOWN_DATA`,
enabled by default) and immediately drops privileges, so `gam.cfg`,
`oauth2.txt` and the cache stay readable and writable by the app. Set
`WEBGAM_CHOWN_DATA=false` if you prefer to own the folder yourself, and make
sure UID 10001 can read the credential files (`chown -R 10001:10001 gam`).

Never commit anything from this folder: `client_secrets.json`,
`oauth2service.json` and `oauth2.txt` are bearer credentials for a Workspace
super-admin.
