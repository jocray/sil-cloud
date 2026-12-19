![SIL Cloud Banner](public/image/preview/silcloud-banner.png)

# SIL Cloud

**Turn any old laptop, home server, or Android phone into a mini-cloud with resource limits and Telegram alerts**

[Website](https://jocray.github.io/sil-cloud/) · [Changelog](changelog/)

![Version](https://img.shields.io/badge/version-0.2.0-ffffff?style=flat-square&labelColor=050505)
![License](https://img.shields.io/badge/license-MIT-ffffff?style=flat-square&labelColor=050505)
![Platform](https://img.shields.io/badge/platform-linux_%26_Termux-ffffff?style=flat-square&labelColor=050505)
![JOCRAY](https://img.shields.io/badge/JOCRAY-050505?style=flat-square&labelColor=ffffff)

SIL = **Several Independent Locations**. Every project gets its own place on your device — a folder, a launch command and a share of RAM/CPU — and lives next to the others without getting in their way.

## Why SIL Cloud?

You wrote a Telegram bot. Then a price scraper. Then a tiny demo site you want to show a friend. Each one is a small process, but each needs a place to live 24/7 — and suddenly you are choosing between renting a VPS and paying monthly for two tiny scripts, or installing Docker and babysitting a daemon, images and volumes just to run three commands. Meanwhile, an old laptop sits in the closet and last year's phone gathers dust in a drawer.

SIL Cloud is the third option. You run one binary on hardware you already own — and it becomes a personal mini-cloud: a web console in the browser, a process supervisor, a resource watchdog, a reverse proxy, live logs, a file manager, a cluster of several devices and a Telegram bot. No Docker, no root, no external services, no CDN. All state lives in a single folder you can back up by copying it.

And it is honest about what it is: a lightweight supervisor with observable quotas for **your own trusted code**, not a container runtime. Untrusted programs still belong in containers or VMs — we say that plainly instead of hiding it in fine print.

## What You Can Do

- **Run independent locations.** Each app gets its own working directory, launch command, ENV, port and RAM/CPU quotas — with auto-start on boot and auto-restart after crashes (1→30 s backoff).
- **Slice memory and CPU.** The watchdog checks every 2 seconds: over-limit RAM → graceful stop and restart; CPU over quota → gentle `SIGSTOP`/`SIGCONT` throttling. Overcommit is allowed, but the console warns you honestly.
- **Ship one file.** Pure Go standard library, `CGO_ENABLED=0`, the console embedded into the binary. Nothing to install next to it.
- **Use it in your language.** The embedded console and the website are available in six languages — RU, EN, DE, FR, ES, IT — with automatic browser language detection and an instant switcher in the header (no page reload).
- **Cluster up to 16 devices.** Laptop + home server + phone in one console: device pills, 5 s polling, online/offline events and a shared RAM/CPU summary.
- **Stay in touch via Telegram & webhooks.** Crash/OOM alerts with the last log lines, chat commands (`/status`, `/list`, `/start`, `/stop`, `/restart`, `/logs`), works behind NAT. Every orchestrator event can also go to your services as a JSON webhook.
- **Share links, not IP:port.** Every running app opens via `/loc/<slug>/` through the built-in reverse proxy — WebSocket and streaming included, protected by the same token as the console.
- **Move projects with one `.zip`.** Export a location (config + files, `+x` preserved), import it on another device. Imported code never auto-starts — you review it first.
- **Know the boundaries.** No namespaces, no cgroups, no walls between your app and the host — convenient orchestration for trusted code, with the limits stated openly.

## How to Use

1. **Launch the daemon.** Download a pre-built binary (or build it from source) and run `./sil-cloud serve --token "my-secret"` — the console is served at `http://127.0.0.1:8080/`.
2. **Log in.** Enter the token on the login screen. It is remembered by the browser; the logout button clears it.
3. **Add a project.** Press **Demo** for an instant built-in example, or **New location**: upload files (ELF binaries and shebang scripts get `chmod +x` automatically), set a command like `./myapp --port $SIL_PORT`, pick RAM/CPU limits.
4. **Start and open.** Press Start — SIL Cloud picks a free port, supervises the process group and exposes the app at `/loc/<slug>/`. Watch live logs, resource meters and the event feed.
5. **Grow your cloud.** Connect up to 16 devices in Settings, enable the Telegram bot and webhooks, and export any location as a `.zip` to move it to another device.

## Console Preview

![SIL Cloud Console Preview](public/image/preview/console-preview.png)

The embedded Black & White console: location cards with live metrics, the device cluster bar, resource meters and the event feed — served straight from the binary, in six languages.

## Installation & Cross-Build

Requires **Go 1.22+** only for building from source. Target platforms: `linux/amd64` and `linux/arm64`, including Android/Termux. A regular user is enough — no root. On macOS/Windows the project compiles and the console works, but launching locations is a deliberate stub.

### Quick Install (Pre-built Binaries)

Every tagged release publishes static binaries — no Go toolchain needed. Check your architecture with `uname -m` (`x86_64` → amd64, `aarch64` → arm64).

```bash
# Linux x86_64 (PC, server, VPS)
curl -L -o sil-cloud https://github.com/jocray/sil-cloud/releases/latest/download/sil-cloud-linux-amd64
chmod +x sil-cloud
./sil-cloud serve --token "my-secret"
```

```bash
# Linux arm64 (ARM servers, Raspberry Pi)
curl -L -o sil-cloud https://github.com/jocray/sil-cloud/releases/latest/download/sil-cloud-linux-arm64
chmod +x sil-cloud
./sil-cloud serve --token "my-secret"
```

```bash
# Android / Termux (most phones are arm64)
pkg update -y
pkg install curl termux-api -y
termux-wake-lock
curl -L -o sil-cloud https://github.com/jocray/sil-cloud/releases/latest/download/sil-cloud-linux-arm64
chmod +x sil-cloud
./sil-cloud serve --data ~/sil-data --listen 127.0.0.1:8080 --token "my-secret"
```

The `releases/latest/download/` links always point to the newest release.

### Building from source

```bash
git clone https://github.com/jocray/sil-cloud.git
cd sil-cloud

# native build
go build -o sil-cloud ./cmd/sil-cloud

# Linux / amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w" -o sil-cloud-linux-amd64 ./cmd/sil-cloud

# Linux / arm64 (ARM servers, Raspberry Pi, Android/Termux)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -ldflags "-s -w" -o sil-cloud-linux-arm64 ./cmd/sil-cloud
```

### Android / Termux

```bash
pkg update -y
pkg install golang git termux-api -y
termux-wake-lock          # keep Android from freezing background processes

git clone https://github.com/jocray/sil-cloud.git
cd sil-cloud
go build -o sil-cloud ./cmd/sil-cloud
./sil-cloud serve --data ~/sil-data --listen 127.0.0.1:8080 --token "my-secret"
```

The daemon finds `sh` in the Termux `PATH` (there is no `/bin/sh` on Android) and extends `PATH` with the Termux bin directory so your apps can see `python`, `node`, `busybox`, etc.

### Run the daemon

```bash
./sil-cloud serve \
  --data ./sil-data \
  --listen 127.0.0.1:8080 \
  --token "my-secret" \
  --port-base 9001 \
  --grace 10
```

| Flag | Env variable | Default | Purpose |
| --- | --- | --- | --- |
| `--data` | `SIL_DATA` | `./sil-data` | Data directory: locations, logs, settings, runtime |
| `--listen` | `SIL_LISTEN` | `127.0.0.1:8080` | Address of the web console, API and reverse proxy |
| `--token` | `SIL_TOKEN` | (empty) | Protection token (empty = no protection) |
| `--port-base` | — | `9001` | First auto-selection port for locations (allowed 1024..65000) |
| `--grace` | — | `10` | Seconds for graceful shutdown before `SIGKILL` (minimum 1) |

Exposing the console to the network (`--listen 0.0.0.0:8080`)? **Always set a long `--token`**: it is the only barrier between the network and process execution on your host. Stop with `Ctrl+C` — a second one forces exit.

## Under the Hood & Documentation

SIL Cloud is written in pure Go with **zero external dependencies**: `go.mod` contains only the module path and the Go version, everything builds with `CGO_ENABLED=0`. The black & white console is vanilla JS/CSS embedded into the binary via `embed` — no CDN, no npm, no frameworks.

| Path | Purpose |
| --- | --- |
| `cmd/sil-cloud/` | Entry point: daemon (`serve`) and CLI client |
| `app/` | Embedded console (`embed.go` + `static/`), including the `i18n.js` six-language module |
| `internal/api/` | REST API, token auth, reverse proxy, cluster gateway |
| `internal/manager/` | Location orchestration: supervisors, watchdog, ports, events |
| `internal/proc/` | Process groups (PGID), signals, metrics from `/proc` |
| `internal/location/` | Location model & store, file operations, `.zip` snapshots |
| `internal/logbuf/` | Ring log buffer and rotating file log |
| `internal/hostinfo/` | Host metrics (Linux/Android), Termux detection |
| `internal/cluster/` | Remote nodes: polling, cache, summary, proxying |
| `internal/notify/` | Telegram bot, alerts and webhooks |
| `internal/config/` | Daemon flags, `daemon.json`, `settings.json` |
| `internal/demoserver/` | Built-in demo server (the `@demo` command) |
| `internal/cli/` | Thin CLI client to a running daemon |
| `web/`, `public/` | Multi-page website and assets for GitHub Pages |

Full documentation — four chapters:

| Chapter | Document |
| --- | --- |
| 0 · Overview & architecture | [docs/0.md](docs/0.md) |
| 1 · Installation, build & launch | [docs/1.md](docs/1.md) |
| 2 · Locations, proxy & snapshots | [docs/2.md](docs/2.md) |
| 3 · Cluster, Telegram, webhooks & REST API | [docs/3.md](docs/3.md) |

## License

Released under the **MIT License** · Created by [JOCRAY](https://jocray.ru).
See [LICENSE](LICENSE) for the full text.