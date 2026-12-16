# PortPanel

**[فارسی](README.fa.md)** · English

A lightweight web panel to manage **port forwarding** on Ubuntu servers — no SSH needed after install.
Forwarding runs in the Linux kernel (nftables DNAT), so it is fast and uses almost no CPU or RAM.

## Features

- Add, edit, delete port forwards (TCP, UDP or both) to any IPv4 destination
- Enable / disable each forward individually (existing connections are cut immediately)
- Live dashboard: CPU, RAM, disk, load, connections, and server network speed chart
- Live speed and total usage **per forward** (upload / download), with switchable units (B/s, MB/s, Mbps, …)
- Total traffic of the server and of all forwards; reset per forward, all forwards, or server
- Download a backup and restore it (merge or replace, with preview and automatic safety backup)
- Persian (RTL) and English UI, dark and light theme
- Works next to Docker, ufw and Xray/3x-ui; self-repairs its rules if another tool removes them
- HTTPS optional, secret URL path, random port, brute-force protection
- Single static binary (~12 MB), small memory footprint (capped at 64 MB), no external services

## Install

On an Ubuntu 20.04 / 22.04 / 24.04 server, as root:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/hmadanigh/portpanel/main/install.sh)
```

The installer prints the panel URL, username and password at the end. **Save the password.**

Options (append after the command): `--port 8080 --path mypanel --user admin --pass 'secret'`, `--version v1.0.0`.

**Server without access to GitHub:** download `portpanel-linux-amd64.tar.gz` (or `arm64`) from the
[Releases](https://github.com/hmadanigh/portpanel/releases) page on another machine, copy it and `install.sh` to the server, then:

```bash
bash install.sh --local portpanel-linux-amd64.tar.gz
```

## Manage from the terminal

```text
portpanel            interactive menu
portpanel info       show panel address
portpanel admin      reset admin password
portpanel set -port 8080 -path newpath
portpanel restart | stop | start | status | logs
portpanel update     update to the latest release (data kept)
portpanel uninstall
```

## How it works

```text
client ──► server:LISTEN_PORT ──(nftables DNAT + masquerade)──► DEST_IP:DEST_PORT
```

- All rules live in a dedicated nftables table `ip portpanel`; nothing else is touched.
- Each forward's connections carry a conntrack mark, used for O(1) per-packet traffic counting,
  for masquerading, and to cut connections when a forward is disabled.
- One narrow iptables `ACCEPT` rule (matching only that mark) is added so Docker/ufw `DROP`
  forward policies do not block forwarded traffic.
- Counters are read over netlink (no process per sample). Sampling is every second only while
  someone has the panel open, otherwise every 5 seconds; totals are saved every 30 seconds.
- The destination sees the server's IP as the client IP (masquerade).

## Development

Requirements: Go 1.24+, Node 20+.

```bash
cd web && npm ci && npm run build   # builds the UI into internal/webui/dist
cd .. && make build                 # linux/amd64 binary in build/amd64
```

UI hot-reload against a running panel: `PANEL=http://SERVER:PORT/PATH/ npm run dev` in `web/`.

Project layout:

```text
cmd/portpanel        entry point and CLI
internal/forwarder   engine interface (+ nft/ the nftables engine)
internal/core        service layer: every change goes through here
internal/stats       counters → live rates and persistent totals, live stream
internal/api         HTTP API + embedded UI
internal/events      event bus (for future notifiers: Telegram, webhooks)
web/                 Vue 3 frontend
```

New forwarding engines (userspace relay, HAProxy, remote node, …) implement `forwarder.Backend`
and are registered in `cmd/portpanel/main.go`; forwards choose their engine with the `backend` field.

## Release

Push a tag `vX.Y.Z`; GitHub Actions builds amd64/arm64 packages and publishes the release.

## License

MIT
