# Updating GAM

GAM publishes one archive per architecture **and** per glibc level:

```
gam-7.53.01-linux-x86_64-glibc2.35.tar.xz
gam-7.53.01-linux-x86_64-glibc2.39.tar.xz
gam-7.53.01-linux-x86_64-legacy.tar.xz
gam-7.53.01-linux-arm64-glibc2.35.tar.xz
…
```

Every asset carries a `digest` (`sha256:…`) in the GitHub releases API. GAM is a
PyInstaller binary, so glibc is mandatory — the runtime image cannot be Alpine.

## At build time

`scripts/gamfetch.py` (copied into the `gamfetch` stage):

1. reads `/releases/latest` (or the tag in `GAM_VERSION`);
2. detects the build architecture and `ldd --version`;
3. picks the newest asset whose glibc requirement is ≤ the host's, else the
   `legacy` build;
4. downloads it with `browser_download_url`, hashes it and compares the digest —
   **no digest, no image**;
5. extracts the `gam7/` tree (sanitising every path and symlink);
6. runs `gam version` with a scratch `GAMCFGDIR`; a non-zero exit fails the build;
7. writes `/opt/gam/<version>`, `/opt/gam/SHA256`, `/opt/gam/VERSION` and the
   `/opt/gam/current` symlink.

The image's version and digest are registered in the database at first boot
(`services.Gam.RegisterBundled`) so the GAM page can show them.

## At runtime

The GAM page (`/gam`) lists the active version, the installed trees and the
latest GitHub release.

`POST /api/gam/update {version}`:

1. one update at a time;
2. resolves the release and selects the asset for the container's architecture
   and glibc with the same rules as the build;
3. downloads to `/data/gam/tmp` and verifies the sha256 (no digest → refused
   unless `GAM_ALLOW_UNVERIFIED_UPDATE=true`);
4. extracts with `ulikunitz/xz` and `archive/tar`, validating every entry;
5. **smoke-tests** `gam version` in the new tree;
6. moves the tree to `/data/gam/installs/<version>`, writes `.webgam-install.json`;
7. flips `/data/gam/current` with a temporary symlink + rename (atomic);
8. records the install and audits the action.

A failed step leaves the current binary untouched. Downloads appear as progress
in the page (the SPA polls `GET /api/gam`).

`POST /api/gam/activate {version}` switches to any installed version — that is
also the rollback path. Running commands are unaffected until they finish: they
already have the old binary mapped.

## Resolution order

`Paths.ResolveBin()` uses `/data/gam/current/gam` when it exists and is
executable, else `GAM_BIN` (`/opt/gam/current/gam`, the image binary). A runtime
install therefore always wins, and deleting `/data/gam/current` is an instant
rollback to the image binary.
