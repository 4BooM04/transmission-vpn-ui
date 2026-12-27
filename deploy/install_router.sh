#!/usr/bin/env bash
set -euo pipefail

ROUTER="${1:-root@192.168.8.1}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MMDB_LOCAL="$ROOT_DIR/build/dbip-country-lite.mmdb"

if [[ ! -f "$ROOT_DIR/build/transmission-ui" ]]; then
  "$ROOT_DIR/deploy/build.sh"
fi

if [[ ! -f "$MMDB_LOCAL" ]]; then
  echo "Downloading offline GeoIP country database..."
  YM="$(date +%Y-%m)"
  if curl -fsSL "https://download.db-ip.com/free/dbip-country-lite-${YM}.mmdb.gz" -o "${MMDB_LOCAL}.gz" 2>/dev/null; then
    gunzip -f "${MMDB_LOCAL}.gz"
  else
    curl -fsSL "https://raw.githubusercontent.com/P3TERX/GeoLite.mmdb/download/GeoLite2-Country.mmdb" -o "$MMDB_LOCAL"
  fi
fi

echo "Deploying to $ROUTER..."
ssh "$ROUTER" "mkdir -p /etc/transmission-ui"
ssh "$ROUTER" "cat > /usr/bin/transmission-ui.new" < "$ROOT_DIR/build/transmission-ui"
ssh "$ROUTER" "cat > /etc/transmission-ui/dbip-country-lite.mmdb" < "$MMDB_LOCAL"
ssh "$ROUTER" "cat > /etc/init.d/transmission-ui" < "$ROOT_DIR/deploy/transmission-ui.init"

ssh "$ROUTER" "
  chmod +x /usr/bin/transmission-ui.new /etc/init.d/transmission-ui
  /etc/init.d/transmission-ui stop 2>/dev/null || true
  mv /usr/bin/transmission-ui.new /usr/bin/transmission-ui
  /etc/init.d/transmission-ui enable
  /etc/init.d/transmission-ui start
  for p in /usr/bin/transmission-ui /etc/transmission-ui/ /etc/init.d/transmission-ui /etc/transmission/; do
    grep -qxF \"\$p\" /etc/sysupgrade.conf 2>/dev/null || echo \"\$p\" >> /etc/sysupgrade.conf
  done
  sleep 2
  /etc/init.d/transmission-ui status
"

echo "Done! Open http://192.168.8.1:9092"
