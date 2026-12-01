# Fix the /data/gam volume ownership and the compose project name

## Context

`docker compose up -d` crash-loops with

```
webgam: gam: cannot create /data/gam/installs: mkdir /data/gam/installs: permission denied
```

and `docker compose down` tries to remove the `default` network of another
stack. Two independent defects are behind that.

1. **The data volume belongs to another UID.** The image runs as `USER 10001:10001`
   and creates its skeleton at boot (`cmd/server/main.go` → `paths.EnsureBase`,
   which `MkdirAll`s `<root>/installs`, `projects`, `tmp`, `cache`, `downloads`).
   `/data/gam` is a named volume, so the `chown -R 10001:10001 /data/gam` baked
   into the image layer is hidden by the mount, and Docker never changes the
   owner of data that is already inside a volume. An *empty* volume does inherit
   the image directory's owner on the first start (verified), but a volume
   created by an older release — or written by root — keeps `0:0` forever, and
   UID 10001 cannot create anything at the volume root. `down -v` is not a fix:
   it throws the data away. The same failure hits `docker run` and the container
   smoke test documented in `docs/testing.md`.

2. **The compose file has no project name.** `docker/docker-compose.yml` lacks a
   top-level `name:`, and the docs tell operators to run `docker compose` from
   inside `docker/`, so Compose derives the project name from the folder:
   `docker`. That namespace is shared with every other stack started from a
   `docker/` directory — on this host `docker_default`, `docker_logs`,
   `docker_mariadb` and `docker_uploads` all belong to `safestorage`
   (`com.docker.compose.project=docker`). webgam therefore joins that project,
   reuses `docker_default`, and `docker compose down` removes a network another
   stack is still attached to. Every sibling repository pins `name:`
   (`fireconverter`, `fitdraw`, `grcnow`, `bundledcmdb`, `qrlight`, …).

## Goal

1. A data volume owned by root (fresh, or left by an older release) works, with
   the application process still running as UID 10001.
2. The published compose file owns a private `webgam` project: `webgam_default`,
   `webgam-data`, `webgam-webgam-1`. `down` never touches another stack.
3. `docker run` without compose also works, without the operator having to
   chown anything.
4. The documented posture (non-root, read-only root filesystem, every capability
   dropped) still holds for the application container.

## Steps

1. `docker-entrypoint.sh` (new, repository root, copied into the image): when it
   starts as root it hands `$GAM_CONFIG_DIR` to `10001:10001` — only when the
   owner is wrong, so restarts stay instant — and then `exec gosu 10001:10001
   /app/webgam "$@"`. As UID 10001 it only execs the binary.
2. `Dockerfile`: install `gosu`, copy the entrypoint with `--chmod=0755`, drop
   `USER 10001:10001` (the entrypoint needs root for the handover and drops
   immediately) and use the script as `ENTRYPOINT`. `HEALTHCHECK` keeps calling
   the binary directly.
3. `docker/docker-compose.yml`: add `name: webgam`, pin the volume name
   (`webgam-data`), add the one-shot `data-init` service (`user: "0:0"`,
   `cap_add: [CHOWN, DAC_OVERRIDE]`, `network_mode: none`, `read_only`) and make
   `webgam` depend on it with `condition: service_completed_successfully`. The
   app service pins `user: "10001:10001"` and keeps `cap_drop: ALL`, so the
   entrypoint is a pass-through there and the app never runs as root.
4. Docs: `setup.md` (start note + troubleshooting rows for the permission error
   and the shared-network error), `development.md` and `testing.md` (the
   hardened `docker run` needs a pre-chown plus `--user 10001:10001`, because
   `--cap-drop ALL` keeps gosu from dropping privileges), `gam.md` (volume mount
   point note), `README.md` (posture bullet).
5. `cmd/server/main.go`: when `paths.EnsureBase` fails with `fs.ErrPermission`,
   add a hint pointing at the volume ownership and the troubleshooting section.
6. Validate: `sh -n`, `gofmt -l`, `go test ./...` (CGO), `docker compose config
   -q`, build the image, start it twice against a throwaway MariaDB (fresh and
   recreated volume), check `stat -c %u:%g` on `/data/gam` and
   `/data/gam/installs`, run the image without compose, and confirm
   `docker compose down` leaves `docker_default` and `safestorage` alone.
7. Commit with conventional prefixes (`fix(docker): …`) and run the mandated
   post-push security review.

## Risks

- One recursive `chown` on the first start after the fix (guarded by `stat`, so
  later starts do nothing). On a volume holding multi-GB work directories it
  takes a moment.
- The image no longer declares `USER 10001`, so "runs as root" style scanners
  flag it; the entrypoint drops to 10001 before the app starts and compose pins
  `user: "10001:10001"`. The Dockerfile comment and `README.md` say so.
- `data-init` needs `CHOWN` and `DAC_OVERRIDE` (the project directories are
  `0700` owned by 10001, so root cannot traverse them without it); it has no
  network and a read-only root filesystem.
- Renaming the volume to `webgam-data` orphans an older `docker_webgam-data`;
  `docs/setup.md` documents how to copy it over.
- `gosu` adds one small Debian package to the runtime image.
