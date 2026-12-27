#!/usr/bin/env bash
# One-command (re)install of Transmission + VPN routing/killswitch + custom Web UI on the router,
# e.g. after a GL.iNet firmware update wiped everything.
#
#   ./deploy/restore.sh                 build (if needed), push bundle, run restore on router
#   ./deploy/restore.sh --build         force rebuild of UI binary first
#   ./deploy/restore.sh --status        only run the health check on the router
#   ./deploy/restore.sh --no-run        only refresh the bundle on the router's external disk
#   ./deploy/restore.sh --router root@192.168.8.1
#
# The bundle lives on the external disk (survives firmware updates):
#   /tmp/mountd/disk1_part1/.transmission-ui-restore/
# After the first run a boot hook in /etc/rc.local auto-repairs the router; if the firmware
# update also wipes rc.local, just SSH in and run:  sh <bundle>/restore.sh
set -euo pipefail

ROUTER="root@192.168.8.1"
BUNDLE_DIR="/tmp/mountd/disk1_part1/.transmission-ui-restore"
FORCE_BUILD=0
RUN=1
STATUS_ONLY=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --router) ROUTER="$2"; shift 2 ;;
    --build) FORCE_BUILD=1; shift ;;
    --no-run) RUN=0; shift ;;
    --status) STATUS_ONLY=1; shift ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SSH=(ssh -o BatchMode=yes -o ConnectTimeout=8 "$ROUTER")

if [[ $STATUS_ONLY -eq 1 ]]; then
  "${SSH[@]}" "sh $BUNDLE_DIR/restore.sh --check"
  exit $?
fi

if [[ $FORCE_BUILD -eq 1 || ! -f "$ROOT_DIR/build/transmission-ui" ]]; then
  "$ROOT_DIR/deploy/build.sh"
fi

MMDB="$ROOT_DIR/build/dbip-country-lite.mmdb"
if [[ ! -f "$MMDB" ]]; then
  echo "Downloading offline GeoIP country database..."
  YM="$(date +%Y-%m)"
  if curl -fsSL "https://download.db-ip.com/free/dbip-country-lite-${YM}.mmdb.gz" -o "${MMDB}.gz" 2>/dev/null; then
    gunzip -f "${MMDB}.gz"
  else
    curl -fsSL "https://raw.githubusercontent.com/P3TERX/GeoLite.mmdb/download/GeoLite2-Country.mmdb" -o "$MMDB"
  fi
fi

push() { # local remote [mode]  (router has no sftp-server: stream over ssh)
  "${SSH[@]}" "cat > '$2.new' && mv '$2.new' '$2' && chmod ${3:-644} '$2'" < "$1"
}

echo "Pushing restore bundle to $ROUTER:$BUNDLE_DIR ..."
"${SSH[@]}" "mkdir -p '$BUNDLE_DIR'"
push "$ROOT_DIR/deploy/router/restore.sh" "$BUNDLE_DIR/restore.sh" 755
push "$ROOT_DIR/deploy/transmission-ui.init" "$BUNDLE_DIR/transmission-ui.init" 755
push "$ROOT_DIR/build/transmission-ui" "$BUNDLE_DIR/transmission-ui" 755
push "$MMDB" "$BUNDLE_DIR/dbip-country-lite.mmdb" 644

if [[ $RUN -eq 1 ]]; then
  echo "Running restore on router..."
  "${SSH[@]}" "sh '$BUNDLE_DIR/restore.sh'"
else
  echo "Bundle refreshed. Run on router: sh $BUNDLE_DIR/restore.sh"
fi
