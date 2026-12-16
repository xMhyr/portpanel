#!/usr/bin/env bash
# PortPanel management menu. Run "portpanel" for the menu or "portpanel <command>".
set -uo pipefail

BIN="/usr/local/portpanel/portpanel"
DATA="/etc/portpanel"
REPO=$(cat /usr/local/portpanel/repo 2>/dev/null || echo "")

red()    { printf '\033[31m%s\033[0m\n' "$*"; }
green()  { printf '\033[32m%s\033[0m\n' "$*"; }
yellow() { printf '\033[33m%s\033[0m\n' "$*"; }

[ "$(id -u)" -eq 0 ] || { red "run as root"; exit 1; }

core() { "$BIN" -data "$DATA" "$@"; }

confirm() {
  read -r -p "$1 [y/N]: " a
  [[ "$a" =~ ^[Yy]$ ]]
}

status_line() {
  if systemctl is-active --quiet portpanel; then
    green "● running   version $("$BIN" version)"
  else
    red "● stopped   version $("$BIN" version)"
  fi
}

do_update() {
  [ -n "$REPO" ] || { red "repository unknown; reinstall with install.sh"; return 1; }
  bash <(curl -Ls "https://raw.githubusercontent.com/$REPO/main/install.sh") --update "$@"
}

do_uninstall() {
  confirm "Remove PortPanel? All forwards stop working" || return 0
  local port
  port=$(core info 2>/dev/null | sed -n 's#^URL:.*:\([0-9]*\)/.*#\1#p')
  systemctl disable --now portpanel 2>/dev/null
  if [ -n "$port" ] && command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active"; then
    ufw delete allow "$port"/tcp >/dev/null 2>&1 || true
  fi
  core teardown || true
  rm -f /etc/systemd/system/portpanel.service /etc/sysctl.d/99-portpanel.conf
  systemctl daemon-reload
  if confirm "Also delete the database and backups in $DATA"; then
    rm -rf "$DATA"
  else
    yellow "data kept in $DATA"
  fi
  rm -rf /usr/local/portpanel
  rm -f /usr/local/bin/portpanel
  green "PortPanel removed"
}

do_bbr() {
  if sysctl net.ipv4.tcp_congestion_control | grep -q bbr; then
    green "BBR is already enabled"
    return
  fi
  cat > /etc/sysctl.d/98-portpanel-bbr.conf <<EOF
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
EOF
  sysctl -q -p /etc/sysctl.d/98-portpanel-bbr.conf && green "BBR enabled"
}

restart() { systemctl restart portpanel && sleep 1 && status_line; }

run_cmd() {
  case "$1" in
    start)     systemctl start portpanel; status_line ;;
    stop)      systemctl stop portpanel; status_line ;;
    restart)   restart ;;
    status)    status_line; systemctl status portpanel --no-pager -n 0 ;;
    log|logs)  journalctl -u portpanel -n 100 --no-pager ;;
    update)    shift; do_update "$@" ;;
    uninstall) do_uninstall ;;
    bbr)       do_bbr ;;
    *)         core "$@" ;; # info, admin, set, version, teardown ...
  esac
}

menu() {
  while true; do
    echo
    echo "  ── PortPanel ─────────────────────────"
    status_line | sed 's/^/  /'
    cat <<'EOF'
   1) Show panel address
   2) Reset admin password
   3) Change admin username
   4) Change panel port
   5) Change secret path
   6) Set HTTPS certificate
   7) Disable HTTPS
   8) Start      9) Stop     10) Restart
  11) Show logs
  12) Enable BBR
  13) Update
  14) Uninstall
   0) Exit
EOF
    read -r -p "  Select: " c
    case "$c" in
      1) core info ;;
      2) core admin && restart ;;
      3) read -r -p "New username: " u && core admin -user "$u" && restart ;;
      4) read -r -p "New port: " p && core set -port "$p" && restart ;;
      5) read -r -p "New path (letters, digits, - _): " p && core set -path "$p" && restart ;;
      6) read -r -p "Certificate file: " cf && read -r -p "Key file: " kf && core set -cert "$cf" -key "$kf" && restart ;;
      7) core set -no-tls && restart ;;
      8) run_cmd start ;;
      9) run_cmd stop ;;
      10) restart ;;
      11) run_cmd logs ;;
      12) do_bbr ;;
      13) do_update ;;
      14) do_uninstall; exit 0 ;;
      0|q) exit 0 ;;
      *) yellow "invalid choice" ;;
    esac
  done
}

if [ $# -gt 0 ]; then run_cmd "$@"; else menu; fi
