#!/bin/sh
# -----------------------------------------------------------------------------
#  webgam — container entrypoint
#
#  The `chown -R 10001:10001 /data/gam` baked into the image is hidden as soon
#  as /data/gam is a volume, and Docker never changes the owner of data that is
#  already in a volume. An empty volume inherits the image's owner on the first
#  start, but a volume created by an older image (or by root) stays root-owned
#  and UID 10001 cannot create /data/gam/installs.
#
#  Started as root, this script hands the data directory to the service account
#  and drops privileges (gosu execs, so PID 1, signals and the exit code stay
#  with webgam itself). Started as UID 10001 — the compose file pins `user:` and
#  prepares the volume with its one-shot data-init service — it only execs the
#  binary.
# -----------------------------------------------------------------------------
set -eu

APP_UID=10001
APP_GID=10001
DATA_DIR="${GAM_CONFIG_DIR:-/data/gam}"

if [ "$(id -u)" = "0" ]; then
	if [ -d "$DATA_DIR" ] && [ "$(stat -c '%u' "$DATA_DIR")" != "$APP_UID" ]; then
		printf 'webgam: handing %s to %s:%s\n' "$DATA_DIR" "$APP_UID" "$APP_GID" >&2
		chown -R "$APP_UID:$APP_GID" "$DATA_DIR"
		chmod 0700 "$DATA_DIR"
	fi
	exec gosu "$APP_UID:$APP_GID" /app/webgam "$@"
fi

exec /app/webgam "$@"
