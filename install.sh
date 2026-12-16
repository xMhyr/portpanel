#!/usr/bin/env bash
# PortPanel installer / updater for Ubuntu (20.04, 22.04, 24.04+).
#
#   bash <(curl -Ls https://raw.githubusercontent.com/xMhyr/portpanel/main/install.sh)
#
# Options:
#   --version vX.Y.Z   install a specific release (default: latest)
#   --local FILE       install from a downloaded portpanel-linux-<arch>.tar.gz (offline servers)
#   --port N           panel port on first install (default: random)
#   --path P           secret URL path on first install (default: random)
#   --user U           admin username on first install (default: random)
#   --pass P           admin password on first install (default: random)
#   --update           update an existing installation, keep all data
set -euo pipefail

REPO="${PORTPANEL_REPO:-xMhyr/portpanel}"
INSTALL_DIR="/usr/local/portpanel"
DATA_DIR="/etc/portpanel"
BIN="$INSTALL_DIR/portpanel"
MENU="/usr/local/bin/portpanel"
UNIT="/etc/systemd/system/portpanel.service"

red()    { printf '\033[31m%s\033[0m\n' "$*"; }
green()  { printf '\033[32m%s\033[0m\n' "$*"; }
yellow() { printf '\033[33m%s\033[0m\n' "$*"; }
blue()   { printf '\033[36m%s\033[0m\n' "$*"; }
die()    { red "✖ $*"; exit 1; }
step()   { blue "› $*"; }

VERSION="latest"; LOCAL=""; PORT=""; UPATH=""; USER_NAME=""; PASS=""; UPDATE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="$2"; shift 2 ;;
    --local)   LOCAL="$2"; shift 2 ;;
    --port)    PORT="$2"; shift 2 ;;
    --path)    UPATH="$2"; shift 2 ;;
    --user)    USER_NAME="$2"; shift 2 ;;
    --pass)    PASS="$2"; shift 2 ;;
    --update)  UPDATE=1; shift ;;
    -h|--help) sed -n '2,15p' "$0"; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
done

# ---------- checks ----------
[ "$(id -u)" -eq 0 ] || die "run as root (sudo -i)"
[ -r /etc/os-release ] || die "cannot detect the operating system"
# Read in a subshell: os-release defines VERSION, which would overwrite ours.
OS_ID=$(. /etc/os-release && echo "${ID:-}")
case "$OS_ID" in
  ubuntu) ;;
  debian) yellow "! Debian is not officially supported but usually works." ;;
  *) die "unsupported OS '${OS_ID:-unknown}': PortPanel supports Ubuntu" ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported CPU architecture: $(uname -m)" ;;
esac
if command -v systemd-detect-virt >/dev/null && [ "$(systemd-detect-virt 2>/dev/null)" = "openvz" ]; then
  yellow "! OpenVZ detected: the kernel may not allow nftables NAT. KVM servers are recommended."
fi

FRESH=1
[ -f "$DATA_DIR/portpanel.db" ] && FRESH=0
[ "$UPDATE" -eq 1 ] && [ "$FRESH" -eq 1 ] && die "PortPanel is not installed; run without --update"

# ---------- dependencies ----------
step "Installing dependencies"
export DEBIAN_FRONTEND=noninteractive
need=""
for p in nftables conntrack iptables curl ca-certificates tar; do
  dpkg -s "$p" >/dev/null 2>&1 || need="$need $p"
done
if [ -n "$need" ]; then
  apt-get update -qq || yellow "! apt-get update failed, trying to install anyway"
  # shellcheck disable=SC2086
  apt-get install -y -qq $need >/dev/null || die "failed to install:$need"
fi
# Ubuntu's nftables.service runs 'flush ruleset' (wiping Docker/ufw rules) when
# started; PortPanel does not need it. Leave it alone if the admin enabled it.
if systemctl is-enabled nftables >/dev/null 2>&1; then
  yellow "! nftables.service is enabled; its /etc/nftables.conf flushes all rules at boot. PortPanel re-applies its own rules afterwards."
fi

# ---------- kernel settings ----------
step "Tuning kernel networking"
modprobe nf_conntrack 2>/dev/null || true
mem_kb=$(awk '/MemTotal/ {print $2}' /proc/meminfo)
if [ "$mem_kb" -ge 1900000 ]; then ct_max=524288; elif [ "$mem_kb" -ge 900000 ]; then ct_max=262144; else ct_max=131072; fi
cat > /etc/sysctl.d/99-portpanel.conf <<EOF
# Managed by PortPanel
net.ipv4.ip_forward = 1
net.netfilter.nf_conntrack_max = $ct_max
net.netfilter.nf_conntrack_tcp_timeout_established = 7200
EOF
sysctl -q -p /etc/sysctl.d/99-portpanel.conf >/dev/null 2>&1 || sysctl -q -w net.ipv4.ip_forward=1 >/dev/null

# ---------- download ----------
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
PKG="$TMP/pkg.tar.gz"
if [ -n "$LOCAL" ]; then
  [ -f "$LOCAL" ] || die "file not found: $LOCAL"
  cp "$LOCAL" "$PKG"
else
  case "$REPO" in __*) die "repository is not set in install.sh (REPO=owner/name) — or use --local FILE" ;; esac
  if [ "$VERSION" = "latest" ]; then
    URL="https://github.com/$REPO/releases/latest/download/portpanel-linux-$ARCH.tar.gz"
  else
    URL="https://github.com/$REPO/releases/download/$VERSION/portpanel-linux-$ARCH.tar.gz"
  fi
  step "Downloading $URL"
  curl -fL --retry 3 --connect-timeout 15 -o "$PKG" "$URL" \
    || die "download failed. If GitHub is blocked on this server, download the file elsewhere and use: --local FILE"
fi
tar -xzf "$PKG" -C "$TMP" || die "the package is corrupt"
[ -f "$TMP/portpanel" ] || die "package does not contain the portpanel binary"
chmod 755 "$TMP/portpanel" "$TMP/portpanel.sh" 2>/dev/null || true
"$TMP/portpanel" version >/dev/null 2>&1 || die "the binary does not run on this system ($ARCH)"

# ---------- install ----------
step "Installing PortPanel $("$TMP/portpanel" version)"
systemctl stop portpanel 2>/dev/null || true
mkdir -p "$INSTALL_DIR" "$DATA_DIR"
chmod 700 "$DATA_DIR"
install -m 755 "$TMP/portpanel" "$BIN"
install -m 755 "$TMP/portpanel.sh" "$MENU"
sed "s#__REPO__#$REPO#g" "$TMP/portpanel.service" > "$UNIT"
echo "$REPO" > "$INSTALL_DIR/repo"

if [ "$FRESH" -eq 1 ]; then
  args=()
  [ -n "$PORT" ] && args+=(-port "$PORT")
  [ -n "$UPATH" ] && args+=(-path "$UPATH")
  [ -n "$USER_NAME" ] && args+=(-user "$USER_NAME")
  [ -n "$PASS" ] && args+=(-pass "$PASS")
  INFO=$("$BIN" -data "$DATA_DIR" init "${args[@]}")
else
  INFO=$("$BIN" -data "$DATA_DIR" info)
fi
PANEL_PORT=$(printf '%s\n' "$INFO" | sed -n 's#^URL:.*://[^/]*:\([0-9]*\)/.*#\1#p')

systemctl daemon-reload
systemctl enable portpanel >/dev/null 2>&1
systemctl restart portpanel

# open the panel port in ufw if it is active
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active" && [ -n "$PANEL_PORT" ]; then
  ufw allow "$PANEL_PORT"/tcp >/dev/null && step "Opened port $PANEL_PORT/tcp in ufw"
fi

sleep 1
if ! systemctl is-active --quiet portpanel; then
  red "PortPanel failed to start. Logs:"
  journalctl -u portpanel -n 30 --no-pager
  exit 1
fi

# show the real public IP when possible (behind NAT the local IP is private)
PUB=$(curl -fs4 --max-time 5 https://api.ipify.org 2>/dev/null || true)
if [ -n "$PUB" ]; then
  INFO=$(printf '%s\n' "$INFO" | sed -E "s#(https?://)[^:/]+:#\1$PUB:#")
fi

echo
green "════════════════════════════════════════════════════"
if [ "$FRESH" -eq 1 ]; then green "  PortPanel installed"; else green "  PortPanel updated (settings and data kept)"; fi
green "════════════════════════════════════════════════════"
printf '%s\n' "$INFO"
echo
if [ "$FRESH" -eq 1 ]; then
  yellow "Save the password now: it is not shown again (reset it with: portpanel admin)."
fi
echo "Manage the panel from the terminal with:  portpanel"
