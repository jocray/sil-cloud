# Changelog

All notable changes to SIL Cloud are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-14

Initial public release.

### Added

- **Location core** (`internal/location`): a location = application + `files/` working directory + `sh -c` command + ENV + port + RAM/CPU quotas. Atomic JSON config writes (temp file + `rename`), slug auto-generation with Cyrillic transliteration, free-slug suffixes (`my-bot-2`, …).
- **Process-group supervisor** (`internal/proc`, `internal/manager`): PGID groups, graceful stop (`SIGCONT` → `SIGTERM` → grace → `SIGKILL`), auto-start on daemon boot, auto-restart after crashes with exponential backoff 1 s → 30 s (reset after ≥ 60 s of stable running). Simple commands are wrapped in `exec`; the leader is reaped immediately and the location stays "alive" while the group holds the output pipe.
- **Real Resource Watchdog**: 2 s tick over the whole process group via `/proc` — RAM-kill on limit exceeded (`oom` event → graceful stop → `crashed`), CPU duty-cycle throttling via `SIGSTOP`/`SIGCONT` (50–1600 ms pauses when usage exceeds the quota by more than 5%), overcommit warnings in the console.
- **Reverse proxy** `/loc/<slug>/`: 307 redirect preserving method and body, `X-Forwarded-For/Host/Proto` + `X-Forwarded-Prefix`, WebSocket upgrades, SSE/streaming, multipart and any HTTP methods; human-readable "stopped" / "not responding" pages.
- **File manager**: upload / download / delete, automatic `chmod +x` for ELF binaries and shebang scripts, executable-bit toggle, path-traversal and symlink protection (`EvalSymlinks` + root check), 256 MB per-file limit, up to 10,000 files listed.
- **`.zip` snapshots**: export/import of a location (config + files, `+x` preserved); anti-zip-slip, symlink ban, limits of 256 MB per file / 512 MB total / 10,000 files; on import the port resets to auto-selection and `auto_start` is disabled; partially created directories are removed on any error.
- **Built-in demo server** (`internal/demoserver`): the `@demo` command runs a zero-file demo location using the same binary, with a live info page and `healthz` liveness check.
- **CLI client** (`internal/cli`): `list`, `status`, `start`, `stop`, `restart`, `logs -n/-f` over the local API; address and token read from `daemon.json` (mode `0600`), overridable with `--data` / `--api` / `--token`.
- **Logs and events**: 3000-line in-memory ring with monotonic `seq`, `run.log` file with rotation at 1 MB, live follow in the console and CLI; 300-event orchestrator feed duplicated into location logs with the `[sil]` prefix.
- **Security baseline**: token protection (`Authorization: Bearer`, `X-SIL-Token`, `?token=`, `sil_token` cookie) with constant-time comparison, loopback-only default listen address with a warning when exposed without a token, CSP on the console page, `nosniff` and `no-referrer` headers.
- **Embedded console** (`app/`): fixed premium Black & White theme (`#050505` / `#ffffff`, no theme switcher), vanilla JS/CSS served from the binary via `embed` — no CDN; modules `utils.js`, `dialogs.js`, `app.js`, `cluster.js` + `style.css` → `cluster.css`. Host metrics with Linux/Android fallbacks and Termux detection (`internal/hostinfo`); macOS/Windows build stubs for development.
- **Device cluster** (`internal/cluster`): connect up to 16 remote nodes — laptop, home server, phone in Termux — into one console. Background `/api/status` polling every 5 s (6 s request timeout), cached node states, `node_online` / `node_offline` events, aggregated RAM/CPU totals across all online devices, transparent request proxying.
- **Cluster gateway** (`internal/api/gateway.go`): routing to a node via `X-SIL-Node: <id>`, `?node=<id>` or a per-location cookie; local credentials and node routing stripped from outgoing requests, `X-SIL-Cluster: 1` added. Always-local endpoints: `/api/settings`, `/api/settings/test-notify`, `/api/nodes/test`, `/api/cluster`.
- **Console cluster UI**: device pills in the header, "Device cluster" summary panel, "Integrations & nodes" settings dialog with a one-off connectivity test (`POST /api/nodes/test`).
- **Built-in Telegram bot** (`internal/notify`): `getUpdates` long polling (25 s) — outgoing connections only, works behind NAT and on a phone. Owner-only `chat_id` allowlist; commands older than 120 s are ignored. Commands: `/status`, `/list`, `/start`, `/stop`, `/restart`, `/logs`, `/help`.
- **Alerts and webhooks** (`internal/notify`): per-kind Telegram alerts (whitelist: `crash`, `oom`, `restart`, `error`, `node_offline`, `node_online`, `stop`, `throttle`; defaults: `crash`, `oom`, `restart`, `node_offline`) with the last 5 log lines attached on `crash` / `oom`; JSON webhook POST for every orchestrator event (64-job queue, 15 s delivery timeout, HTTP ≥ 300 counts as an error).
- **Persistent settings store** (`internal/config/settings.go`): `settings.json` with mode `0600`, masked settings API (`GET/PUT /api/settings`, `POST /api/settings/test-notify`) exposing only presence flags (`has_token`, `has_bot_token`); node URL/ID validation, `local` ID reserved.
- **Modular package architecture**: `internal/api` split into `api.go` / `locations.go` / `proxy.go` / `gateway.go`; `internal/manager` into `manager.go` / `lifecycle.go` / `supervisor.go` / `status.go` / `netenv.go` / `events.go`; `internal/notify` into `notify.go` / `transport.go` / `format.go` / `telegram.go`; `internal/location` into `location.go` / `files.go` / `snapshot.go`.
- **Multi-page bilingual website** (`web/`, `public/`): RU/EN language switch, interactive documentation with copy-to-clipboard and `#docs-N` deep links, fixed Black & White design, deploy workflow with asset and internal-link checks.
- **Documentation**: four chapters mirrored in English and Russian (`docs/en/0.md`–`3.md`, `docs/ru/0.md`–`3.md`); READMEs written in the JOCRAY Lab style.