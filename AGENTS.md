# AGENTS.md · SIL Cloud

Main entry point for AI agents (Claude Code, Qwen, Cursor, Windsurf).
Read this file in full before any task, then read the relevant skills from the table below.
A task may span multiple areas — read all applicable skills.

## Project

SIL Cloud (Several Independent Locations) — a personal micro-orchestrator by JOCRAY Lab.
A single static Go binary turns a Linux PC, home server, or Android smartphone (Termux)
into a personal mini-cloud: process supervisor, resource watchdog (RAM-kill + CPU throttling),
reverse proxy `/loc/<slug>/`, file manager, live logs, `.zip` snapshots,
a cluster of up to 16 devices, a Telegram bot, and webhooks.

Version — `config.Version` in `internal/config/config.go` (currently 0.1.0), license MIT.
Target platforms — `linux/amd64`, `linux/arm64` (Android/Termux). On macOS/Windows the project
compiles and the console/API work, but launching locations is an intentional stub.

Zero external dependencies: standard Go library only (`go.mod` = module + go 1.22),
everything builds with `CGO_ENABLED=0`.
Console and website — vanilla HTML/CSS/JS without CDN or bundlers; the console is embedded
into the binary via `embed`.

Boundaries are honest: quota observation with reaction (watchdog, 2 s step), no namespaces/cgroups.
A tool for trusted code, not a replacement for Docker/Kubernetes.
Go comments and API error messages — in Russian; documentation is bilingual (RU/EN).

Repository: https://github.com/jocray/sil-cloud · Website: https://jocray.github.io/sil-cloud/

## Directory Map

| Path | Purpose |
| --- | --- |
| `cmd/sil-cloud/` | Entry point: daemon (`serve`, default subcommand) and CLI subcommand dispatcher |
| `app/` | Embedded console: `embed.go` (`//go:embed static`) + `static/` (`index.html`, `style.css`, `cluster.css`, `utils.js`, `dialogs.js`, `app.js`, `cluster.js`) |
| `internal/api/` | REST API, token authentication, reverse proxy, cluster gateway (`api.go`, `locations.go`, `proxy.go`, `gateway.go`) |
| `internal/manager/` | Location orchestration (`manager.go`, `lifecycle.go`, `supervisor.go`, `status.go`, `netenv.go`, `events.go`) |
| `internal/proc/` | Process groups (PGID), signals, `/proc` metrics (`proc.go`, `proc_linux.go`, `proc_other.go`, `usage_linux.go`) |
| `internal/location/` | Model and storage (`location.go`), file operations (`files.go`), `.zip` snapshots (`snapshot.go`) |
| `internal/logbuf/` | Ring buffer for logs (`ring.go`) and file log with rotation (`file.go`) |
| `internal/hostinfo/` | Linux/Android host metrics, Termux detection, non-Linux stub |
| `internal/cluster/` | Remote nodes: 5 s polling, cache, summary, proxying (`cluster.go`) |
| `internal/notify/` | Telegram bot, alerts, webhooks (`notify.go`, `transport.go`, `format.go`, `telegram.go`) |
| `internal/config/` | Daemon flags, `daemon.json`, `settings.json` (`config.go`, `settings.go`) |
| `internal/demoserver/` | Built-in demo server (`@demo` command) |
| `internal/cli/` | Thin CLI client for the running daemon |
| `web/` | Multi-page GitHub Pages website: `index.html`, `templates/`, `css/`, `js/` |
| `public/` | Website assets: JOCRAY fonts, logos, banners, `robots.txt`, `sitemap.xml` |
| `docs/en/`, `docs/ru/` | Documentation: chapters 0–3, mirrored RU/EN |
| `.agents/skills/` | Profile skills for agents (see below) |
| `.github/workflows/` | `ci.yml` (vet + build + cross-build), `deploy.yml` (Pages: asset and link checks) |

## Mandatory Checks Before Completing ANY Task

Run from the repository root — everything must pass without errors:

```bash
gofmt -l .        # output must be empty (otherwise gofmt -w on affected files)
go vet ./...
go build ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sil-cloud
```

Additionally, as in CI (`.github/workflows/ci.yml`):

```bash
go build -o sil-cloud ./cmd/sil-cloud
./sil-cloud version
./sil-cloud help
```

If you edit `app/static/` or `web/`, run the asset and internal link checks
from `.github/workflows/deploy.yml`, open the console, and click "Demo".

If you change behavior, flags, or limits, synchronously update `docs/en/`, `docs/ru/`,
`README.md`, `README_ru.md`, and record it in `CHANGELOG.md`.

## Profile Skills — When to Read Which

| Skill | Mandatory reading when changing |
| --- | --- |
| `.agents/skills/pure-go-stdlib/SKILL.md` | Any Go backend: `cmd/`, `internal/`, `app/embed.go` |
| `.agents/skills/bw-embedded-ui/SKILL.md` | Embedded console `app/static/` and website `web/` |
| `.agents/skills/jocray-docs-style/SKILL.md` | Documentation `docs/`, `README.md`, `README_ru.md`, `CHANGELOG.md` (and website texts) |

## Untouchable Invariants (details in the skills)

- `go.mod` contains only `module` and `go`. No `require`, no third-party packages.
- Atomic config writes (`.tmp` + `os.Rename`); `daemon.json` and `settings.json` — permissions `0600`.
- File operations — only inside the location's `files/`: `safeRelPath` + `filepath.EvalSymlinks`.
- Snapshot import: anti-zip-slip, symlinks forbidden, port → 0 (auto-select), `auto_start` → false.
- Tokens are compared via `crypto/subtle.ConstantTimeCompare`; secrets never appear
  in the settings API (only `has_token` / `has_bot_token`), event feed, logs, or documentation examples.
- Console and website theme — fixed Black & White; theme switcher is forbidden.
- Do not remove or "simplify" Termux/`/proc` fallbacks and non-Linux stubs.

## Quick Local Smoke Test

```bash
go build -o sil-cloud ./cmd/sil-cloud
./sil-cloud serve --data ./tmp-data --listen 127.0.0.1:8080 --token dev-token
# open http://127.0.0.1:8080/, log in with dev-token, click "Demo",
# check the card, live logs, files, and opening /loc/demo/
```

Replace secrets in issues/PRs/screenshots with placeholders. Vulnerabilities — only via private
Security advisory (see `CONTRIBUTING.md`), not via public issues.