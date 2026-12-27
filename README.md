# transmission-vpn-ui

Lightweight custom Web UI for `transmission-daemon` on GL.iNet / OpenWrt routers.

Features:
- Always-visible Transmission VPN safety verdict (`SAFE` / `WARNING` / `LEAK_RISK`) checking `uid` policy route, WireGuard interface, `blackhole` killswitch, `bind-address-ipv4`, daemon `gid`, and handshake freshness.
- Exposed torrent peer IP and country check vs router direct WAN IP.
- In-UI WireGuard tunnel switcher (`wgclient1`–`wgclient4`) with automatic stop-before-switch and rollback on failure.
- Offline peer GeoIP (country flags and names via local `.mmdb`).
- External drive free/total space, subfolder tree picker, drag-and-drop queue ordering, global settings, and auto-pause at 100%.

## Install on a GL.iNet / OpenWrt Router

1. Add the signed `opkg` feed once via SSH:
   ```sh
   wget -qO- https://4boom04.github.io/transmission-vpn-ui/install-feed.sh | sh
   ```
2. Install from the GL.iNet admin UI: **Applications → Plug-ins**, search for `transmission-vpn-ui`, and click **Install**.
   (Or run `opkg install transmission-vpn-ui` over SSH.)
3. Open `http://<router-lan-ip>:9092` (for example `http://192.168.8.1:9092`).

On first install, Transmission is locked to the first enabled WireGuard client tunnel (`wgclient1`–`wgclient4`). You can switch tunnels anytime inside the **VPN** drawer.

## Surviving Firmware Updates

When upgrading GL.iNet firmware, keep **Keep settings** checked. The package registers these paths in `/etc/sysupgrade.conf`:

- `/usr/bin/transmission-ui`
- `/usr/libexec/transmission-ui/`
- `/etc/transmission-ui/`
- `/etc/init.d/transmission-ui`
- `/etc/config/transmission`
- `/etc/transmission/`
- `/etc/firewall.user`
- `/etc/rc.local`
- `/etc/opkg/customfeeds.conf`
- `/etc/opkg/keys/`

A boot hook in `/etc/rc.local` runs `/usr/libexec/transmission-ui/restore.sh --auto` 90 seconds after boot to reinstall missing `opkg` packages (like `transmission-daemon`), reapply IPv4/IPv6 killswitch rules, ensure per-tunnel DNS is running, and start the UI.

## Supported Architectures

- `aarch64_cortex-a53` (GL-MT6000 Flint 2, GL-MT3000, GL-MT2500, GL-AXT1800)
- `aarch64_generic`
- `arm_cortex-a7_neon-vfpv4`
- `mipsel_24kc`

## Publishing Your Own Feed (`4BooM04/transmission-vpn-ui`)

1. Build locally once to generate `.keys/opkg.sec` and `packaging/opkg.pub`:
   ```bash
   ./packaging/build_feed.sh
   ```
2. Create the public GitHub repository `4BooM04/transmission-vpn-ui`.
3. In repository **Settings → Secrets and variables → Actions**, add secret `OPKG_SIGNING_KEY` with value:
   ```bash
   base64 < .keys/opkg.sec | tr -d '\n'
   ```
4. In **Settings → Pages**, set **Source** to **GitHub Actions**.
5. Commit `packaging/opkg.pub` (never commit `.keys/`), push to `main`, and push a version tag:
   ```bash
   git tag v1.0.0 && git push origin main v1.0.0
   ```
