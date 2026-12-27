#!/bin/sh
# restore.sh - idempotent restore of Transmission + VPN killswitch/routing + custom Web UI
# on a GL.iNet GL-MT6000 (OpenWrt) after a firmware update. Also switches the tunnel
# Transmission is locked to.
#
# Runs ON THE ROUTER. Lives in a bundle directory on the external disk, which survives
# firmware updates:  /tmp/mountd/disk1_part1/.transmission-ui-restore/
#
# Usage:
#   sh restore.sh                      full idempotent restore (keeps the selected tunnel;
#                                      first install: first enabled wgclient tunnel)
#   sh restore.sh --check              report problems only, change nothing (exit 1 if any)
#   sh restore.sh --auto               boot hook mode: restore only if --check finds problems
#   sh restore.sh --set-tunnel wgclientN   lock Transmission to tunnel wgclient<N>.
#                                      Daemon is stopped first, so traffic is blocked while
#                                      switching. Rolls back to the previous tunnel on failure
#                                      (disable with --no-rollback).
#
# Tunnel wgclientN maps to: group wgclientN (gid 2000+100N), routing table 1000+N,
# DNS instance port 2053+100N.
#
# Bundle files expected next to this script:
#   transmission-ui            linux/arm64 web UI binary
#   dbip-country-lite.mmdb     offline GeoIP DB
#   transmission-ui.init       procd init script
#   restore.conf (optional)    overrides for the variables below

BUNDLE_DIR="$(cd "$(dirname "$0")" && pwd)"
[ -f "$BUNDLE_DIR/restore.conf" ] && . "$BUNDLE_DIR/restore.conf"

TR_USER="${TR_USER:-transmission}"
TR_PREF="${TR_PREF:-5000}"
DOWNLOAD_DIR="${DOWNLOAD_DIR:-/tmp/mountd/disk1_part1/Download}"
UI_LISTEN="${UI_LISTEN:-192.168.8.1:9092}"
PACKAGES="${PACKAGES:-transmission-daemon curl wireguard-tools}"

STATE_DIR=/etc/transmission-ui
TUNNEL_CONF="$STATE_DIR/tunnel.conf"   # TR_TUNNEL=wgclientN  (selected tunnel, survives updates)
APPLIED="$STATE_DIR/tunnel.applied"    # A_IF/A_GID/A_DNS/A_UID of the rules currently installed
FW_USER=/etc/firewall.user
SETTINGS=/etc/transmission/settings.json
LOCK=/tmp/transmission-restore.lock
MODE=run
SET_TUNNEL=""
ROLLBACK=1

while [ $# -gt 0 ]; do
	case "$1" in
		--check) MODE=check ;;
		--auto) MODE=auto ;;
		--set-tunnel) shift; SET_TUNNEL="${1:-}" ;;
		--no-rollback) ROLLBACK=0 ;;
		*) echo "unknown option: $1" >&2; exit 2 ;;
	esac
	shift
done
valid_tunnel() {
	case "$1" in
		wgclient[1-9]*)
			num="${1#wgclient}"
			case "$num" in
				*[!0-9]*) return 1 ;;
				*) return 0 ;;
			esac
			;;
		*) return 1 ;;
	esac
}

list_wgclients() {
	uci show network 2>/dev/null | sed -n "s/^network\.wgclient\([1-9][0-9]*\)\.proto='wgclient'$/\1/p" | sort -n | sed 's/^/wgclient/'
}

if [ -n "$SET_TUNNEL" ] && ! valid_tunnel "$SET_TUNNEL"; then
	echo "invalid tunnel '$SET_TUNNEL' (expected wgclient<N>)" >&2
	exit 2
fi

log() { echo "[restore] $*"; logger -t transmission-restore "$*" 2>/dev/null; }
die() { log "ERROR: $*"; rmdir "$LOCK" 2>/dev/null; exit 1; }

get_tr_uid() { id -u "$TR_USER" 2>/dev/null || echo 224; }
daemon_pid() { pidof transmission-daemon 2>/dev/null | awk '{print $1}'; }

# ------------------------------------------------------------ tunnel selection
tunnel_enabled() {
	uci -q get "network.$1" >/dev/null 2>&1 && [ "$(uci -q get "network.$1.disabled")" != 1 ]
}

mkdir -p "$STATE_DIR"
PREV_IF=""
[ -f "$APPLIED" ] && PREV_IF="$(sed -n 's/^A_IF=//p' "$APPLIED")"
[ -z "$PREV_IF" ] && [ -f "$TUNNEL_CONF" ] && PREV_IF="$(sed -n 's/^TR_TUNNEL=//p' "$TUNNEL_CONF")"

if [ -n "$SET_TUNNEL" ]; then
	WG_IFACE="$SET_TUNNEL"
else
	sel=""
	[ -f "$TUNNEL_CONF" ] && sel="$(sed -n 's/^TR_TUNNEL=//p' "$TUNNEL_CONF")"
	# install made before tunnel switching existed: it was locked to wgclient2
	if [ -z "$sel" ] && [ ! -f "$APPLIED" ] && iptables -S OUTPUT 2>/dev/null | grep -q "gid-owner 2200 -j transmission_killswitch"; then
		sel=wgclient2
	fi
	if [ -n "$sel" ]; then
		if ! valid_tunnel "$sel" || ! tunnel_enabled "$sel"; then
			sel=""
		fi
	fi
	if [ -z "$sel" ]; then
		for cand in $(list_wgclients); do
			if tunnel_enabled "$cand"; then sel="$cand"; break; fi
		done
	fi
	WG_IFACE="${sel:-wgclient1}"
fi
TUN_N="${WG_IFACE#wgclient}"
TR_GROUP="$WG_IFACE"
TR_GID="$(awk -F: -v g="$WG_IFACE" '$1==g{print $3; exit}' /etc/group 2>/dev/null)"
case "$TR_GID" in ''|*[!0-9]*) TR_GID=$((2000 + TUN_N * 100)) ;; esac
TR_TABLE="$(uci -q get "network.$WG_IFACE.ip4table" 2>/dev/null)"
case "$TR_TABLE" in ''|*[!0-9]*) TR_TABLE=$((1000 + TUN_N)) ;; esac

# ---------------------------------------------------------------- health check
PROBLEMS=""
check_health() {
	PROBLEMS=""
	uid="$(get_tr_uid)"
	[ -x /usr/bin/transmission-daemon ] || PROBLEMS="$PROBLEMS daemon-not-installed"
	[ -d /etc/transmission/resume ] && [ -d /etc/transmission/torrents ] || PROBLEMS="$PROBLEMS config-dir-subdirs-missing"
	command -v wg >/dev/null 2>&1 || PROBLEMS="$PROBLEMS wireguard-tools-missing"
	command -v curl >/dev/null 2>&1 || PROBLEMS="$PROBLEMS curl-missing"
	pid="$(daemon_pid)"
	if [ -z "$pid" ]; then
		PROBLEMS="$PROBLEMS daemon-not-running"
	elif [ "$(awk '/^Gid:/{print $2}' "/proc/$pid/status")" != "$TR_GID" ]; then
		PROBLEMS="$PROBLEMS daemon-wrong-gid"
	fi
	iptables -S transmission_killswitch >/dev/null 2>&1 || PROBLEMS="$PROBLEMS ipv4-killswitch-missing"
	ip6tables -S transmission_killswitch >/dev/null 2>&1 || PROBLEMS="$PROBLEMS ipv6-killswitch-missing"
	if iptables -S transmission_killswitch 2>/dev/null | grep -q -- "-o wgclient"; then
		iptables -S transmission_killswitch | grep -q -- "-o $WG_IFACE -j ACCEPT" || PROBLEMS="$PROBLEMS killswitch-wrong-tunnel"
		iptables -S transmission_killswitch | grep -- "-o wgclient" | grep -qv -- "-o $WG_IFACE " && PROBLEMS="$PROBLEMS killswitch-allows-other-tunnel"
	fi
	iptables -t nat -S OUTPUT 2>/dev/null | grep -q "gid-owner $TR_GID.*REDIRECT" || PROBLEMS="$PROBLEMS dns-redirect-missing"
	ip rule show | grep -q "uidrange $uid-$uid lookup $TR_TABLE" || PROBLEMS="$PROBLEMS uid-rule-missing"
	ip -6 rule show | grep -q "uidrange $uid-$uid blackhole" || PROBLEMS="$PROBLEMS ipv6-blackhole-missing"
	pgrep -f "dnsmasq.conf.$WG_IFACE" >/dev/null 2>&1 || PROBLEMS="$PROBLEMS tunnel-dnsmasq-missing"
	[ -x /usr/bin/transmission-ui ] || PROBLEMS="$PROBLEMS ui-not-installed"
	[ -n "$(pidof transmission-ui 2>/dev/null)" ] || PROBLEMS="$PROBLEMS ui-not-running"
	# GL.iNet creates this mark rule itself for the wgclient group policy. We cannot create it.
	iptables -t mangle -S 2>/dev/null | grep -q "gid-owner $TR_GID -j MARK" || log "WARN: GL.iNet group mark rule for gid $TR_GID not found (re-save the VPN group policy in GL UI)"
}

report() {
	if [ -z "$PROBLEMS" ]; then
		log "healthy: Transmission + killswitch + routing + UI all OK (tunnel $WG_IFACE)"
		return 0
	fi
	log "problems found:$PROBLEMS"
	return 1
}

if [ "$MODE" = check ]; then
	check_health
	report
	exit $?
fi

# ------------------------------------------------------------------ lock + auto
mkdir "$LOCK" 2>/dev/null || { echo "[restore] already running (lock $LOCK)"; exit 0; }
trap 'rmdir "$LOCK" 2>/dev/null' EXIT

if [ "$MODE" = auto ]; then
	check_health
	if [ -z "$PROBLEMS" ]; then
		log "auto: nothing to do"
		exit 0
	fi
	log "auto: repairing:$PROBLEMS"
fi

[ -f "$BUNDLE_DIR/transmission-ui" ] || die "bundle file missing: $BUNDLE_DIR/transmission-ui"
[ -f "$BUNDLE_DIR/transmission-ui.init" ] || die "bundle file missing: $BUNDLE_DIR/transmission-ui.init"

if [ -n "$SET_TUNNEL" ]; then
	tunnel_enabled "$WG_IFACE" || die "$WG_IFACE is not enabled in the GL.iNet UI. Nothing changed."
	log "switching Transmission tunnel: ${PREV_IF:-none} -> $WG_IFACE"
else
	log "selected tunnel: $WG_IFACE (gid $TR_GID, table $TR_TABLE)"
fi

# ---------------------------------------------------------- 1. wait for tunnel
LIMIT=60
[ -n "$SET_TUNNEL" ] && LIMIT=8
TUNNEL_IP=""
i=0
ip -4 addr show dev "$WG_IFACE" 2>/dev/null | grep -q 'inet ' || {
	log "$WG_IFACE has no address yet, trying ifup (GL.iNet usually brings it up late after a firmware update)"
	ifup "$WG_IFACE" 2>/dev/null
}
while [ "$i" -lt "$LIMIT" ]; do
	TUNNEL_IP="$(ip -4 addr show dev "$WG_IFACE" 2>/dev/null | awk '/inet /{print $2}' | cut -d/ -f1 | head -n1)"
	[ -n "$TUNNEL_IP" ] && break
	i=$((i + 1))
	sleep 3
done
[ -n "$TUNNEL_IP" ] || die "$WG_IFACE has no IPv4 address. Enable that WireGuard client in the GL.iNet UI first (no tunnel: refusing to start Transmission). Nothing changed."
log "tunnel $WG_IFACE up, ip $TUNNEL_IP"

# switching: block all torrent traffic first by stopping the daemon
if [ -n "$SET_TUNNEL" ]; then
	/etc/init.d/transmission stop 2>/dev/null
	sleep 1
fi

# ----------------------------------------- 2. firewall killswitch + routing (first!)
TR_UID="$(get_tr_uid)"
DNS_PORT="$(uci -q get "dhcp.$WG_IFACE.port")"
[ -n "$DNS_PORT" ] || DNS_PORT="$(awk -F= '/^port=/{print $2; exit}' "/var/etc/dnsmasq.conf.$WG_IFACE" 2>/dev/null)"
[ -n "$DNS_PORT" ] || DNS_PORT=$((2053 + TUN_N * 100))

# remove the rules of the previously applied tunnel (only exactly what we added)
teardown_old() {
	A_IF=""; A_GID=2200; A_DNS=2253; A_UID="$TR_UID"
	[ -f "$APPLIED" ] && . "$APPLIED"
	[ "$A_GID" = "$TR_GID" ] && [ "$A_UID" = "$TR_UID" ] && [ "$A_DNS" = "$DNS_PORT" ] && return 0
	for ipt in iptables ip6tables; do
		while $ipt -D OUTPUT -m owner --gid-owner "$A_GID" -j transmission_killswitch 2>/dev/null; do :; done
		while $ipt -D OUTPUT -m owner --uid-owner "$A_UID" -j transmission_killswitch 2>/dev/null; do :; done
	done
	for proto in udp tcp; do
		while iptables -t nat -D OUTPUT -p $proto -m owner --gid-owner "$A_GID" --dport 53 -j REDIRECT --to-ports "$A_DNS" 2>/dev/null; do :; done
	done
}

# older installs had an unmanaged, hardcoded wgclient2 section in firewall.user: drop it
migrate_legacy_firewall() {
	grep -q '^# Transmission DNS redirection to wgclient2' "$FW_USER" || return 0
	grep -q '^ip rule add uidrange 224-224 lookup 1002 pref 5000$' "$FW_USER" || return 0
	[ -f "$FW_USER.bak-pre-tunnel-switch" ] || cp "$FW_USER" "$FW_USER.bak-pre-tunnel-switch"
	sed -i '/^# Transmission DNS redirection to wgclient2/,/^ip rule add uidrange 224-224 lookup 1002 pref 5000$/d' "$FW_USER"
	log "migrated legacy hardcoded wgclient2 section out of firewall.user (backup: firewall.user.bak-pre-tunnel-switch)"
}

install_firewall_block() {
	[ -f "$FW_USER" ] || printf '#!/bin/sh\n' > "$FW_USER"
	migrate_legacy_firewall
	teardown_old
	tmp="/tmp/firewall.user.$$"
	block="/tmp/firewall.block.$$"
	{
		echo "# BEGIN TRANSMISSION-VPN (managed by restore.sh - do not edit)"
		echo "TR_IF=\"$WG_IFACE\"; TR_UID=$TR_UID; TR_GID=$TR_GID; TR_TBL=$TR_TABLE; TR_PREF=$TR_PREF; TR_DNS=$DNS_PORT"
		cat <<'EOF'
# keep LAN traffic out of the VPN mark
iptables -t mangle -C OUTPUT -o br-lan -j RETURN 2>/dev/null || iptables -t mangle -I OUTPUT 1 -o br-lan -j RETURN
iptables -t mangle -C OUTPUT -d 192.168.8.0/24 -j RETURN 2>/dev/null || iptables -t mangle -I OUTPUT 2 -d 192.168.8.0/24 -j RETURN
# DNS of the Transmission group goes to the tunnel's dnsmasq instance
for proto in udp tcp; do
	iptables -t nat -C OUTPUT -p $proto -m owner --gid-owner $TR_GID --dport 53 -j REDIRECT --to-ports $TR_DNS 2>/dev/null || \
		iptables -t nat -I OUTPUT 1 -p $proto -m owner --gid-owner $TR_GID --dport 53 -j REDIRECT --to-ports $TR_DNS
done
# IPv4 killswitch: only the tunnel (plus LAN/loopback for the UI) is allowed
iptables -N transmission_killswitch 2>/dev/null
iptables -F transmission_killswitch
iptables -A transmission_killswitch -p tcp --sport 9091 -j ACCEPT
iptables -A transmission_killswitch -p udp --dport 51820 -j ACCEPT
iptables -A transmission_killswitch -o lo -j ACCEPT
iptables -A transmission_killswitch -o br-lan -j ACCEPT
iptables -A transmission_killswitch -o "$TR_IF" -j ACCEPT
iptables -A transmission_killswitch -j DROP
iptables -C OUTPUT -m owner --gid-owner $TR_GID -j transmission_killswitch 2>/dev/null || iptables -I OUTPUT 1 -m owner --gid-owner $TR_GID -j transmission_killswitch
iptables -C OUTPUT -m owner --uid-owner $TR_UID -j transmission_killswitch 2>/dev/null || iptables -I OUTPUT 1 -m owner --uid-owner $TR_UID -j transmission_killswitch
# IPv6 killswitch: no IPv6 for Transmission at all (only LAN/loopback for the UI)
ip6tables -N transmission_killswitch 2>/dev/null
ip6tables -F transmission_killswitch
ip6tables -A transmission_killswitch -p tcp --sport 9091 -j ACCEPT
ip6tables -A transmission_killswitch -o lo -j ACCEPT
ip6tables -A transmission_killswitch -o br-lan -j ACCEPT
ip6tables -A transmission_killswitch -j DROP
ip6tables -C OUTPUT -m owner --gid-owner $TR_GID -j transmission_killswitch 2>/dev/null || ip6tables -I OUTPUT 1 -m owner --gid-owner $TR_GID -j transmission_killswitch
ip6tables -C OUTPUT -m owner --uid-owner $TR_UID -j transmission_killswitch 2>/dev/null || ip6tables -I OUTPUT 1 -m owner --uid-owner $TR_UID -j transmission_killswitch
# routing: tunnel table carries the client src IP, Transmission uid uses that table
tun_ip=$(ip -4 addr show dev "$TR_IF" 2>/dev/null | awk '/inet /{print $2}' | cut -d/ -f1)
[ -n "$tun_ip" ] && ip route replace default dev "$TR_IF" proto static scope global src "$tun_ip" table $TR_TBL 2>/dev/null
ip rule del pref $TR_PREF 2>/dev/null
ip rule add uidrange $TR_UID-$TR_UID lookup $TR_TBL pref $TR_PREF
ip -6 rule show | grep -q "uidrange $TR_UID-$TR_UID blackhole" || ip -6 rule add priority $((TR_PREF - 1)) uidrange $TR_UID-$TR_UID blackhole
EOF
		echo "# END TRANSMISSION-VPN"
	} > "$block"
	sed '/^# BEGIN TRANSMISSION-VPN/,/^# END TRANSMISSION-VPN/d' "$FW_USER" | sed '/^exit 0$/d' > "$tmp"
	cat "$block" >> "$tmp"
	echo "exit 0" >> "$tmp"
	cat "$tmp" > "$FW_USER"
	chmod +x "$FW_USER"
	rm -f "$tmp" "$block"
	# make sure the firewall actually includes firewall.user
	if ! uci show firewall 2>/dev/null | grep -q "path='/etc/firewall.user'"; then
		uci add firewall include >/dev/null
		uci set firewall.@include[-1].path='/etc/firewall.user'
		uci set firewall.@include[-1].reload='1'
		uci commit firewall
	fi
	sh "$FW_USER"
	printf 'A_IF=%s\nA_GID=%s\nA_DNS=%s\nA_UID=%s\n' "$WG_IFACE" "$TR_GID" "$DNS_PORT" "$TR_UID" > "$APPLIED"
}
install_firewall_block
log "firewall killswitch (IPv4+IPv6) locked to $WG_IFACE, DNS redirect :$DNS_PORT, uid $TR_UID -> table $TR_TABLE applied"

# The DNS redirect above needs the per-tunnel dnsmasq instance. After a firmware update
# GL.iNet's instances are often not running yet; without them Transmission cannot resolve any name.
if ! pgrep -f "dnsmasq.conf.$WG_IFACE" >/dev/null 2>&1; then
	log "no dnsmasq instance for $WG_IFACE, restarting dnsmasq"
	/etc/init.d/dnsmasq restart
	sleep 5
	pgrep -f "dnsmasq.conf.$WG_IFACE" >/dev/null 2>&1 || log "WARN: dnsmasq instance for $WG_IFACE still missing; Transmission DNS will fail (safe, but no downloads)"
fi

# ---------------------------------------------------------- 3. opkg packages
need=""
for p in $PACKAGES; do
	opkg list-installed 2>/dev/null | grep -q "^$p - " || need="$need $p"
done
if [ -n "$need" ]; then
	log "installing packages:$need"
	opkg update || die "opkg update failed (no internet?)"
	# shellcheck disable=SC2086
	opkg install $need || die "opkg install failed:$need"
	TR_UID="$(get_tr_uid)"
	install_firewall_block
fi

# ---------------------------------------------------------- 4. user / group
grep -q "^$TR_GROUP:" /etc/group || echo "$TR_GROUP:x:$TR_GID:root" >> /etc/group
id "$TR_USER" >/dev/null 2>&1 || die "user $TR_USER does not exist after install"

# ---------------------------------------------------------- 5. UCI config
mkdir -p "$DOWNLOAD_DIR" 2>/dev/null
mkdir -p /etc/transmission/resume /etc/transmission/torrents /etc/transmission/blocklists
chown -R "$TR_USER:$TR_GROUP" /etc/transmission
uci -q get transmission.@transmission[0] >/dev/null 2>&1 || uci add transmission transmission >/dev/null
T='transmission.@transmission[0]'
setdef() { uci -q get "$T.$1" >/dev/null 2>&1 || uci set "$T.$1=$2"; }
# baseline only when absent (never clobber values saved from the UI)
setdef peer_port 51413
setdef dht_enabled true
setdef pex_enabled true
setdef lpd_enabled false
setdef utp_enabled false
setdef port_forwarding_enabled false
setdef download_queue_enabled true
setdef download_queue_size 4
setdef peer_limit_global 240
setdef peer_limit_per_torrent 128
setdef cache_size_mb 32
setdef nice 10
setdef umask 18
setdef start_added_torrents true
setdef rename_partial_files true
setdef incomplete_dir_enabled false
setdef preallocation 0
# critical values, always enforced
uci set "$T.enabled=1"
uci set "$T.user=$TR_USER"
uci set "$T.group=$TR_GROUP"
uci set "$T.config_dir=/etc/transmission"
uci set "$T.download_dir=$DOWNLOAD_DIR"
uci set "$T.bind_address_ipv4=$TUNNEL_IP"
uci set "$T.rpc_enabled=1"
uci set "$T.rpc_bind_address=127.0.0.1"
uci set "$T.rpc_port=9091"
uci set "$T.rpc_authentication_required=false"
uci set "$T.rpc_whitelist_enabled=false"
uci set "$T.rpc_host_whitelist_enabled=false"

uci_changed="$(uci changes transmission 2>/dev/null)"
FRESH_JSON=0
if [ ! -s "$SETTINGS" ] || ! grep -q '"bind-address-ipv4"' "$SETTINGS"; then
	FRESH_JSON=1
fi
if [ "$FRESH_JSON" = 1 ]; then
	uci set "$T.config_overwrite=1"
else
	uci set "$T.config_overwrite=0"
fi
uci commit transmission

# ---------------------------------------------------------- 6. (re)start daemon only if needed
pid="$(daemon_pid)"
need_restart=0
[ -z "$pid" ] && need_restart=1
[ -n "$pid" ] && [ "$(awk '/^Gid:/{print $2}' "/proc/$pid/status")" != "$TR_GID" ] && need_restart=1
[ -n "$uci_changed" ] && need_restart=1
[ "$FRESH_JSON" = 1 ] && need_restart=1
if [ -s "$SETTINGS" ]; then
	grep -q "\"bind-address-ipv4\": \"$TUNNEL_IP\"" "$SETTINGS" || need_restart=1
	grep -q '"rpc-bind-address": "127.0.0.1"' "$SETTINGS" || need_restart=1
fi

/etc/init.d/transmission enable
if [ "$need_restart" = 1 ]; then
	log "restarting transmission-daemon"
	/etc/init.d/transmission stop
	sleep 2
	if [ "$FRESH_JSON" = 0 ] && [ -s "$SETTINGS" ]; then
		sed -i "s|\"bind-address-ipv4\": *\"[^\"]*\"|\"bind-address-ipv4\": \"$TUNNEL_IP\"|; s|\"rpc-bind-address\": *\"[^\"]*\"|\"rpc-bind-address\": \"127.0.0.1\"|" "$SETTINGS"
	fi
	/etc/init.d/transmission start
	sleep 3
	if [ "$FRESH_JSON" = 1 ]; then
		# settings.json was generated from UCI; stop UCI from overwriting later UI-saved settings
		uci set "$T.config_overwrite=0"
		uci commit transmission
	fi
else
	log "transmission-daemon already correct, not restarting"
fi
printf 'TR_TUNNEL=%s\n' "$WG_IFACE" > "$TUNNEL_CONF"

# ---------------------------------------------------------- 7. web UI
install_file() { # src dst mode  -> 0 changed, 1 unchanged, 2 missing src
	[ -f "$1" ] || return 2
	if [ -f "$2" ] && cmp -s "$1" "$2"; then return 1; fi
	cp "$1" "$2.new" && chmod "$3" "$2.new" && mv "$2.new" "$2"
}
mkdir -p /etc/transmission-ui
ui_changed=0
install_file "$BUNDLE_DIR/transmission-ui" /usr/bin/transmission-ui 755; [ $? -eq 0 ] && ui_changed=1
install_file "$BUNDLE_DIR/dbip-country-lite.mmdb" /etc/transmission-ui/dbip-country-lite.mmdb 644; [ $? -eq 0 ] && ui_changed=1
install_file "$BUNDLE_DIR/transmission-ui.init" /etc/init.d/transmission-ui 755; [ $? -eq 0 ] && ui_changed=1
/etc/init.d/transmission-ui enable
if [ "$ui_changed" = 1 ] || [ -z "$(pidof transmission-ui 2>/dev/null)" ]; then
	log "(re)starting transmission-ui on $UI_LISTEN"
	/etc/init.d/transmission-ui restart
	sleep 2
fi

# ---------------------------------------------------------- 8. persistence across firmware updates
for p in /usr/bin/transmission-ui /etc/transmission-ui/ /etc/init.d/transmission-ui /etc/transmission/ \
	/etc/config/transmission /etc/firewall.user /etc/rc.local; do
	grep -qxF "$p" /etc/sysupgrade.conf 2>/dev/null || echo "$p" >> /etc/sysupgrade.conf
done

HOOK_MARK="# transmission-vpn-restore hook"
if ! grep -qF "$HOOK_MARK" /etc/rc.local 2>/dev/null; then
	tmp="/tmp/rc.local.$$"
	sed '/^exit 0$/d' /etc/rc.local > "$tmp"
	cat >> "$tmp" <<EOF
$HOOK_MARK
( i=0; while [ \$i -lt 60 ] && [ ! -f "$BUNDLE_DIR/restore.sh" ]; do i=\$((i+1)); sleep 5; done; \\
  [ -f "$BUNDLE_DIR/restore.sh" ] && sleep 90 && sh "$BUNDLE_DIR/restore.sh" --auto >>/tmp/transmission-restore.log 2>&1 ) &
exit 0
EOF
	cat "$tmp" > /etc/rc.local
	rm -f "$tmp"
	log "boot hook installed in /etc/rc.local (auto-repair after firmware updates)"
fi

# ---------------------------------------------------------- 9. verify
sleep 2
check_health
report
rc=$?
tries=1
[ -n "$SET_TUNNEL" ] && tries=4
n=0
v=""
verdict=""
while [ "$n" -lt "$tries" ]; do
	n=$((n + 1))
	v="$(curl -s --max-time 15 "http://$UI_LISTEN/api/vpn-status?refresh=1" 2>/dev/null)"
	verdict="$(echo "$v" | sed -n 's/.*"verdict":"\([A-Z_]*\)".*/\1/p')"
	[ "$verdict" = SAFE ] && break
	[ "$n" -lt "$tries" ] && sleep 5
done
if [ -n "$v" ]; then
	log "UI verdict: $verdict  $(echo "$v" | grep -o '"interface":"[^"]*"')  $(echo "$v" | grep -o '"exposedIp":"[^"]*"')  $(echo "$v" | grep -o '"exposedCountry":{[^}]*}')"
	if [ -n "$SET_TUNNEL" ]; then
		[ "$verdict" = SAFE ] || { log "ERROR: verdict is $verdict, expected SAFE"; rc=1; }
		echo "$v" | grep -q "\"interface\":\"$WG_IFACE\"" || { log "ERROR: UI reports a different tunnel than $WG_IFACE"; rc=1; }
	fi
else
	log "WARN: UI did not answer on http://$UI_LISTEN"
	rc=1
fi

if [ "$rc" -ne 0 ] && [ -n "$SET_TUNNEL" ] && [ "$ROLLBACK" = 1 ] && [ -n "$PREV_IF" ] && [ "$PREV_IF" != "$WG_IFACE" ]; then
	log "switch to $WG_IFACE failed, rolling back to $PREV_IF"
	rmdir "$LOCK" 2>/dev/null
	trap - EXIT
	exec sh "$0" --set-tunnel "$PREV_IF" --no-rollback
fi
[ -n "$SET_TUNNEL" ] && [ "$rc" -eq 0 ] && log "switch complete: Transmission is locked to $WG_IFACE"
exit $rc
