#!/usr/bin/env python3
"""Build a deterministic OpenWrt/opkg .ipk package (tar.gz format) without external tar quirks."""

import argparse
import gzip
import io
import os
import tarfile

MTIME = 1700000000

POSTINST = """#!/bin/sh
[ -n "$IPKG_INSTROOT" ] && exit 0

for p in \\
	/usr/bin/transmission-ui \\
	/usr/libexec/transmission-ui/ \\
	/etc/transmission-ui/ \\
	/etc/init.d/transmission-ui \\
	/etc/config/transmission \\
	/etc/transmission/ \\
	/etc/firewall.user \\
	/etc/rc.local \\
	/etc/opkg/customfeeds.conf \\
	/etc/opkg/keys/; do
	grep -qxF "$p" /etc/sysupgrade.conf 2>/dev/null || echo "$p" >> /etc/sysupgrade.conf
done

/etc/init.d/transmission-ui enable 2>/dev/null || true
/etc/init.d/transmission-ui restart 2>/dev/null || true

# Run VPN killswitch/routing setup and GeoIP DB download asynchronously so opkg returns immediately.
( sleep 2 && sh /usr/libexec/transmission-ui/restore.sh --auto ) </dev/null >>/tmp/transmission-restore.log 2>&1 &
exit 0
"""

PRERM = """#!/bin/sh
[ -n "$IPKG_INSTROOT" ] && exit 0
/etc/init.d/transmission-ui stop 2>/dev/null || true
exit 0
"""

CONFFILES = "/etc/transmission-ui/tunnel.conf\n"


def add_bytes(tf: tarfile.TarFile, name: str, data: bytes, mode: int) -> None:
    info = tarfile.TarInfo(name=name)
    info.size = len(data)
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = MTIME
    tf.addfile(info, io.BytesIO(data))


def add_dir(tf: tarfile.TarFile, name: str, mode: int = 0o755) -> None:
    info = tarfile.TarInfo(name=name)
    info.type = tarfile.DIRTYPE
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = MTIME
    tf.addfile(info)


def make_targz(entries: list[tuple[str, bytes, int]], dirs: list[str] | None = None) -> bytes:
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.USTAR_FORMAT) as tf:
        for d in dirs or []:
            add_dir(tf, d)
        for name, data, mode in entries:
            add_bytes(tf, name, data, mode)
    out = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0) as gz:
        gz.write(raw.getvalue())
    return out.getvalue()


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--arch", required=True)
    ap.add_argument("--version", required=True)
    ap.add_argument("--bin", required=True, dest="bin_path")
    ap.add_argument("--out", required=True)
    ap.add_argument("--control-out", default="")
    args = ap.parse_args()

    repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    files_root = os.path.join(repo_root, "packaging", "files")

    with open(args.bin_path, "rb") as f:
        ui_bin = f.read()
    with open(os.path.join(files_root, "usr", "libexec", "transmission-ui", "restore.sh"), "rb") as f:
        restore_sh = f.read()
    with open(os.path.join(files_root, "etc", "init.d", "transmission-ui"), "rb") as f:
        init_sh = f.read()

    installed_bytes = len(ui_bin) + len(restore_sh) + len(init_sh)
    installed_kb = (installed_bytes + 1023) // 1024

    control = (
        f"Package: transmission-vpn-ui\n"
        f"Version: {args.version}\n"
        f"Depends: transmission-daemon, curl, wireguard-tools\n"
        f"Section: net\n"
        f"Architecture: {args.arch}\n"
        f"Maintainer: 4BooM04\n"
        f"Installed-Size: {installed_kb}\n"
        f"Description: Lightweight Transmission Web UI with WireGuard VPN killswitch, tunnel switcher, and offline peer GeoIP\n"
    )

    if args.control_out:
        os.makedirs(os.path.dirname(args.control_out) or ".", exist_ok=True)
        with open(args.control_out, "w", encoding="utf-8") as f:
            f.write(control)

    debian_binary = b"2.0\n"
    control_tgz = make_targz([
        ("./control", control.encode("utf-8"), 0o644),
        ("./conffiles", CONFFILES.encode("utf-8"), 0o644),
        ("./postinst", POSTINST.encode("utf-8"), 0o755),
        ("./prerm", PRERM.encode("utf-8"), 0o755),
    ])
    data_tgz = make_targz(
        entries=[
            ("./usr/bin/transmission-ui", ui_bin, 0o755),
            ("./usr/libexec/transmission-ui/restore.sh", restore_sh, 0o755),
            ("./etc/init.d/transmission-ui", init_sh, 0o755),
        ],
        dirs=[
            "./etc",
            "./etc/init.d",
            "./usr",
            "./usr/bin",
            "./usr/libexec",
            "./usr/libexec/transmission-ui",
        ],
    )

    os.makedirs(os.path.dirname(args.out) or ".", exist_ok=True)
    ipk_bytes = make_targz([
        ("./debian-binary", debian_binary, 0o644),
        ("./control.tar.gz", control_tgz, 0o644),
        ("./data.tar.gz", data_tgz, 0o644),
    ])
    with open(args.out, "wb") as f:
        f.write(ipk_bytes)
    print(f"Built {args.out} ({len(ipk_bytes)} bytes)")


if __name__ == "__main__":
    main()
