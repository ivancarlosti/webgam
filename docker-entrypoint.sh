#!/bin/sh
# -----------------------------------------------------------------------------
#  webgam — container entrypoint
#
#  The `chown -R 10001:10001 /data/gam` baked into the image is hidden as soon
#  as /data/gam is a mount, and Docker never changes the owner of files that are
#  already there. A bind mount of the repository's `gam` folder belongs to the
#  host user, so UID 10001 cannot read gam.cfg or write oauth2.txt and the GAM
#  cache until this script hands the folder over.
#
#  Started as root, this script optionally takes ownership of the data directory
#  (WEBGAM_CHOWN_DATA, on by default) and drops privileges; gosu execs, so PID 1,
#  signals and the exit code stay with webgam itself. Started as UID 10001 it
#  only execs the binary.
# -----------------------------------------------------------------------------
set -eu

APP_UID=10001
APP_GID=10001
DATA_DIR="${GAM_CONFIG_DIR:-/data/gam}"
CHOWN_DATA="${WEBGAM_CHOWN_DATA:-true}"

case "$CHOWN_DATA" in
0 | false | no | off) CHOWN_DATA=false ;;
*) CHOWN_DATA=true ;;
esac

if [ "$(id -u)" = "0" ]; then
	if [ "$CHOWN_DATA" = "true" ] && [ -d "$DATA_DIR" ]; then
		if [ "$(stat -c '%u' "$DATA_DIR")" != "$APP_UID" ]; then
			printf 'webgam: handing %s to %s:%s\n' "$DATA_DIR" "$APP_UID" "$APP_GID" >&2
			chown -R "$APP_UID:$APP_GID" "$DATA_DIR"
		fi
		# gam.cfg and oauth2.txt are bearer credentials for a Workspace
		# super-admin: only the service account may read them.
		chmod 0700 "$DATA_DIR"
	fi
	exec gosu "$APP_UID:$APP_GID" /app/webgam "$@"
fi

exec /app/webgam "$@"
