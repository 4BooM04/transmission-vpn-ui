#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-1.0.0}"
SIGN_KEY="${SIGN_KEY:-$ROOT_DIR/.keys/opkg.sec}"
PUB_KEY="${PUB_KEY:-$ROOT_DIR/packaging/opkg.pub}"
FEED_URL="${FEED_URL:-https://4boom04.github.io/transmission-vpn-ui}"
FEED_DIR="$ROOT_DIR/dist/feed"
TMP_DIR="$ROOT_DIR/build/feed-tmp"

rm -rf "$FEED_DIR" "$TMP_DIR"
mkdir -p "$FEED_DIR" "$TMP_DIR" "$(dirname "$SIGN_KEY")"

echo "==> Building Svelte frontend..."
(cd "$ROOT_DIR/web" && npm run check && npm run build)

echo "==> Building pure-Go usign tool..."
USIGN="$TMP_DIR/usign"
(cd "$ROOT_DIR" && go build -o "$USIGN" ./cmd/usign)

if [[ ! -f "$SIGN_KEY" ]]; then
  echo "==> Generating new OpenWrt opkg signing keypair at $SIGN_KEY ..."
  "$USIGN" -G -p "$PUB_KEY" -s "$SIGN_KEY"
elif [[ ! -f "$PUB_KEY" ]]; then
  echo "ERROR: signing key exists at $SIGN_KEY but public key $PUB_KEY is missing" >&2
  exit 1
fi

KEY_FP="$("$USIGN" -F -p "$PUB_KEY")"
echo "==> Signing key fingerprint: $KEY_FP"

# opkg_arch:GOOS:GOARCH:extra_env
TARGETS=(
  "aarch64_cortex-a53:linux:arm64:"
  "aarch64_generic:linux:arm64:"
  "arm_cortex-a7_neon-vfpv4:linux:arm:GOARM=7"
  "mipsel_24kc:linux:mipsle:GOMIPS=softfloat"
)

for entry in "${TARGETS[@]}"; do
  IFS=':' read -r arch goos goarch extra <<<"$entry"
  echo "==> Building package for $arch ($goos/$goarch ${extra})..."
  bin_path="$TMP_DIR/transmission-ui-$arch"
  (
    cd "$ROOT_DIR"
    if [[ -n "$extra" ]]; then
      env GOOS="$goos" GOARCH="$goarch" "$extra" CGO_ENABLED=0 go build -ldflags="-s -w" -o "$bin_path" .
    else
      env GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 go build -ldflags="-s -w" -o "$bin_path" .
    fi
  )

  arch_dir="$FEED_DIR/$arch"
  mkdir -p "$arch_dir"
  pkg_file="transmission-vpn-ui_${VERSION}_${arch}.ipk"
  pkg_path="$arch_dir/$pkg_file"
  ctrl_path="$TMP_DIR/control-$arch"

  python3 "$ROOT_DIR/packaging/make_ipk.py" \
    --arch "$arch" \
    --version "$VERSION" \
    --bin "$bin_path" \
    --out "$pkg_path" \
    --control-out "$ctrl_path"

  size="$(wc -c < "$pkg_path" | tr -d ' ')"
  sha256="$(python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$pkg_path")"

  {
    grep -v '^Description:' "$ctrl_path"
    echo "Filename: $pkg_file"
    echo "Size: $size"
    echo "SHA256sum: $sha256"
    grep '^Description:' "$ctrl_path"
    echo ""
  } > "$arch_dir/Packages"

  gzip -n -9 -c "$arch_dir/Packages" > "$arch_dir/Packages.gz"
  "$USIGN" -S -m "$arch_dir/Packages" -s "$SIGN_KEY" -x "$arch_dir/Packages.sig"
done

cp "$PUB_KEY" "$FEED_DIR/key.pub"

cat > "$FEED_DIR/install-feed.sh" <<EOF
#!/bin/sh
set -eu

FEED_URL="${FEED_URL}"
FEED_NAME="transmission_vpn_ui"
SUPPORTED="aarch64_cortex-a53 aarch64_generic arm_cortex-a7_neon-vfpv4 mipsel_24kc"

ARCH=""
BEST_PRIO=-1
while read -r kw a prio; do
	[ "\$kw" = "arch" ] || continue
	case " \$SUPPORTED " in
		*" \$a "*)
			if [ "\$prio" -gt "\$BEST_PRIO" ]; then
				BEST_PRIO="\$prio"
				ARCH="\$a"
			fi
			;;
	esac
done <<EOT
\$(opkg print-architecture)
EOT

if [ -z "\$ARCH" ]; then
	echo "ERROR: No supported architecture found. Router architectures:" >&2
	opkg print-architecture >&2
	exit 1
fi

echo "Detected supported architecture: \$ARCH"

TMP_KEY="/tmp/transmission-vpn-ui.pub"
if command -v curl >/dev/null 2>&1; then
	curl -fsSL "\$FEED_URL/key.pub" -o "\$TMP_KEY"
else
	wget -qO "\$TMP_KEY" "\$FEED_URL/key.pub"
fi

FP="\$(usign -F -p "\$TMP_KEY")"
mkdir -p /etc/opkg/keys
mv "\$TMP_KEY" "/etc/opkg/keys/\$FP"
chmod 644 "/etc/opkg/keys/\$FP"
echo "Installed signing key: /etc/opkg/keys/\$FP"

CUSTOM_FEEDS="/etc/opkg/customfeeds.conf"
touch "\$CUSTOM_FEEDS"
sed -i "/^src\\/gz \$FEED_NAME /d" "\$CUSTOM_FEEDS"
echo "src/gz \$FEED_NAME \$FEED_URL/\$ARCH" >> "\$CUSTOM_FEEDS"

for p in /etc/opkg/customfeeds.conf /etc/opkg/keys/; do
	grep -qxF "\$p" /etc/sysupgrade.conf 2>/dev/null || echo "\$p" >> /etc/sysupgrade.conf
done

opkg update
echo ""
echo "Feed added! Install from GL.iNet UI: Applications -> Plug-ins -> search 'transmission-vpn-ui'"
echo "Or via SSH: opkg install transmission-vpn-ui"
EOF
chmod +x "$FEED_DIR/install-feed.sh"

cat > "$FEED_DIR/index.html" <<EOF
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>transmission-vpn-ui opkg feed</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 720px; margin: 2rem auto; padding: 0 1rem; background: #0d1117; color: #e6edf3; }
    pre { background: #161b22; border: 1px solid #30363d; border-radius: 8px; padding: 1rem; overflow-x: auto; }
    code { color: #79c0ff; }
    a { color: #58a6ff; }
  </style>
</head>
<body>
  <h1>transmission-vpn-ui</h1>
  <p>Version <strong>${VERSION}</strong> &middot; Signing key fingerprint: <code>${KEY_FP}</code></p>
  <h2>Add feed to a GL.iNet / OpenWrt router</h2>
  <pre><code>wget -qO- ${FEED_URL}/install-feed.sh | sh</code></pre>
  <p>Then open <strong>Applications &rarr; Plug-ins</strong> in the GL.iNet admin UI and install <code>transmission-vpn-ui</code>, or run:</p>
  <pre><code>opkg install transmission-vpn-ui</code></pre>
  <h2>Architectures</h2>
  <ul>
    <li><a href="aarch64_cortex-a53/">aarch64_cortex-a53</a> (GL-MT6000 Flint 2, GL-MT3000, GL-MT2500, GL-AXT1800)</li>
    <li><a href="aarch64_generic/">aarch64_generic</a></li>
    <li><a href="arm_cortex-a7_neon-vfpv4/">arm_cortex-a7_neon-vfpv4</a></li>
    <li><a href="mipsel_24kc/">mipsel_24kc</a></li>
  </ul>
</body>
</html>
EOF

echo "==> Feed built in $FEED_DIR"
ls -la "$FEED_DIR"
