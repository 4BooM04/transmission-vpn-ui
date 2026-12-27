# Router restore after firmware update

Firmware updates wipe opkg packages and `/usr/bin`. `restore.sh` rebuilds everything.

## From your Mac
```bash
./deploy/restore.sh            # build if needed, push bundle, run restore on router
./deploy/restore.sh --build    # force rebuild of UI binary first
./deploy/restore.sh --status   # health check only, changes nothing
./deploy/restore.sh --no-run   # only refresh the bundle on the router's disk
```

## Directly on the router (no Mac needed)
The bundle lives on the external disk, which survives firmware updates:
```sh
sh /tmp/mountd/disk1_part1/.transmission-ui-restore/restore.sh          # full restore
sh /tmp/mountd/disk1_part1/.transmission-ui-restore/restore.sh --check  # status only
```

## Choosing the VPN tunnel
First install locks Transmission to the first enabled `wgclientN` tunnel. Change it any time in the web UI
(VPN badge -> "Torrent VPN tunnel" -> pick tunnel -> Switch), or on the router:
```sh
sh /tmp/mountd/disk1_part1/.transmission-ui-restore/restore.sh --set-tunnel wgclient3
```
A switch stops Transmission first (traffic blocked), removes the old killswitch/DNS/routing rules, applies the
new ones, restarts the daemon with the tunnel's group, and verifies `SAFE` + the right interface.
On failure it rolls back to the previous tunnel. The choice is stored in `/etc/transmission-ui/tunnel.conf`
and survives firmware updates. Mapping: `wgclientN` = group gid `2000+100N`, table `1000+N`, DNS port `2053+100N`.
Only WireGuard client tunnels (`wgclient<N>`, any configured WireGuard client) are supported, not OpenVPN.

## What it does (idempotent, safe to re-run)
1. Waits for `wgclient2` to be up. Refuses to start Transmission without a tunnel.
2. Writes the managed `TRANSMISSION-VPN` block into `/etc/firewall.user` and applies it BEFORE the daemon starts:
   IPv4 and IPv6 killswitch chains, DNS redirect, `uid 224 -> table 1002`, IPv6 blackhole for uid 224.
   The `YOUTOO WGCLIENT` block is left untouched.
3. Installs `transmission-daemon`, `curl`, `wireguard-tools` via `opkg` if missing.
4. Sets UCI: `group=wgclient2` (gid 2200, required by the killswitch), `bind_address_ipv4` = tunnel IP, RPC on `127.0.0.1:9091`.
   Restarts the daemon only if something changed.
5. Installs the UI binary, GeoIP DB and init script, and starts `transmission-ui` on `192.168.8.1:9092`.
6. Adds paths to `/etc/sysupgrade.conf` and a boot hook to `/etc/rc.local`.
   The hook runs `restore.sh --auto` 90 s after boot and repairs the router only if `--check` finds problems.
7. Verifies the result and prints the UI verdict plus the exposed IP and country.

## Overrides
Put variables such as `WG_IFACE`, `TR_GID`, `TR_TABLE`, `DOWNLOAD_DIR` in `restore.conf` next to `restore.sh` in the bundle.

## Notes
- If a firmware update also wipes `/etc/rc.local`, SSH in and run the command above once.
- The GL.iNet group mark rule (`LOCAL_POLICY ... gid-owner 2200`) is created by GL firmware. If the script warns about it, re-save the wgclient2 group policy in the GL UI.
- Run `./deploy/restore.sh --no-run` after UI changes to keep the on-disk bundle current.
