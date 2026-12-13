---
name: pure-go-stdlib
description: Hard architectural rules for the SIL Cloud Go backend — standard library only (go.mod without require), CGO_ENABLED=0 builds for linux/amd64 and linux/arm64 (Android/Termux), modular packages without monoliths, build tags and Termux fallbacks, security invariants (atomic 0600 configs, safeRelPath/EvalSymlinks, anti-zip-slip, crypto/subtle), Russian comments and API errors. Read on any changes in cmd/, internal/, and app/embed.go.
---

# Skill: pure Go + standard library (SIL Cloud backend)

Applies to `cmd/sil-cloud/`, all `internal/*` packages, and `app/embed.go`.
Violating any item is a task blocker, even if the build and tests pass.

## 1. Zero External Dependencies

- `go.mod` contains exactly two directives: `module github.com/jocray/sil-cloud` and `go 1.22`.
  Any `require`, `replace`, third-party packages, and `go get` are forbidden. Need functionality —
  look for it in the standard library or design on top of it. This is a feature of the project, not an accident.
- Everything must build with `CGO_ENABLED=0` for `linux/amd64` and `linux/arm64` (Android/Termux).
  No cgo; the only "assets" in the binary are the console via `//go:embed static` (`app/embed.go`).
- Go 1.22 features are used: `ServeMux` patterns with methods (`"GET /api/status"`),
  `r.PathValue`, generics (see `utsToString` in `hostinfo_linux.go`). Do not downgrade the Go version
  and do not replace these mechanisms with hand-rolled routers.
- Check before delivery (mandatory):

```bash
gofmt -l .        # output empty
go vet ./...
go build ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sil-cloud
```

## 2. Modularity: one file — one task

No monoliths. New functionality is spread across existing packages and role-files;
a new role — a new file, not 500 lines at the end of an old one. Examples of splitting:

| Package | Files and roles |
| --- | --- |
| `internal/api` | `api.go` — routing/auth/response helpers; `locations.go` — CRUD/actions/logs/files/snapshots/demo; `proxy.go` — reverse proxy `/loc/`; `gateway.go` — settings and routing to nodes |
| `internal/manager` | `manager.go` — structs/constructor/Boot/Shutdown; `lifecycle.go` — Start/Stop/Restart/CRUD/Import/Export; `supervisor.go` — launch/watchdog/finalization/auto-restart; `status.go` — snapshots for API; `netenv.go` — ports/ENV/helpers; `events.go` — event feed |
| `internal/notify` | `notify.go` — dispatcher and delivery queue; `transport.go` — HTTP sending and synchronous channel test; `format.go` — HTML formatting; `telegram.go` — bot on getUpdates |
| `internal/location` | `location.go` — model/validation/storage; `files.go` — file operations; `snapshot.go` — zip export/import |

- Dependencies point inward: `manager` knows nothing about `cluster`/`notify`;
  external subsystems publish events via `Manager.Emit` and read the feed by cursor `Events(after)`.
- The base `api.New` is not modified for the cluster — extensions are plugged in
  via `api.NewWithExtensions` (the gateway wraps the base handler).

## 3. Cross-platform and Termux

- Linux system code is isolated with build tags: `//go:build linux` (`proc_linux.go`,
  `usage_linux.go`, `hostinfo_linux.go`) and `//go:build !linux` (`proc_other.go`,
  `hostinfo_other.go`). Non-Linux stubs must compile and degrade gracefully:
  the console/API work, launching locations returns a clear error in Russian.
- On Android there is no `/bin/sh`: the shell is looked up via `exec.LookPath("sh")`, then
  `/data/data/com.termux/files/usr/bin/sh`, `/system/bin/sh`, `/bin/sh` (see `shellPath`).
  The process `PATH` is extended with the Termux directory, `HOME`/`PWD` point into `files/` (see `buildEnv`).
- `/proc` on Android may be partially closed: `Usage.OK = false` → `warn` event,
  quota control is temporarily impossible, the UI survives zero metrics. Fallbacks are mandatory:
  RSS — `statm` → `VmRSS` from `status`; host — `syscall.Sysinfo` → refinement from
  `/proc/meminfo` / `/proc/uptime`. Termux detection — `TERMUX_VERSION`, `PREFIX`, `/data/data/com.termux`.
- Process invariants (`internal/proc`): `Setpgid` (PGID = leader PID), the leader is reaped
  by `cmd.Wait()` immediately, stdout/stderr go through an own `os.Pipe` (grandchildren don't hold Wait);
  stop `SIGCONT → SIGTERM → grace → SIGKILL`; `Stop` is idempotent (`sync.Once`).
- Watchdog — 2 s tick; CPU is counted in USER_HZ = 100 ticks from `utime+stime`, EMA smoothing;
  throttling — `SIGSTOP`/`SIGCONT` pauses of 50–1600 ms when the quota is exceeded by more than 5%;
  restart backoff 1→30 s, reset after ≥60 s of stable operation. Do not change these constants
  without synchronously updating the documentation.
- Locking: `Entry` fields are protected by `manager.mu`; network polls are performed outside locks;
  the acquisition order is always `cluster.mu → manager.mu`; the `gen` generation cuts off stale
  supervisors. The free-slug selection callback on import is called WITHOUT holding the Store lock.

## 4. Security invariants (untouchable)

- **Atomic config writes**: temporary file `.tmp` + `os.Rename`
  (`writeConfigLocked`, `writeLocked`, `WriteRuntime`). Files with secrets —
  `daemon.json` and `settings.json` — are created with permissions `0600`.
- **File operations** are limited to the location's `files/`: `safeRelPath` forbids empty paths,
  NUL, absolute paths, and `..`; download/delete/chmod go through `ResolveFile`
  with `filepath.EvalSymlinks` and a root check; only regular files are served
  (symlinks and special files are hidden). Limits: 256 MB per file, up to 10,000 files in the listing.
- **`.zip` snapshots**: anti-zip-slip (all entries only under `files/`, via `safeRelPath`),
  symlinks and special files forbidden, limits 256 MB per file / 512 MB total / 10,000 files /
  1 MB per `snapshot.json`; on any error, the partially created directory is removed.
  Import always resets `port` to 0 (auto-select) and disables `auto_start` —
  foreign code does not start on its own.
- **Tokens**: comparison only via `crypto/subtle.ConstantTimeCompare`; accepted
  `Authorization: Bearer`, `X-SIL-Token`, `?token=`, cookie `sil_token`.
  The settings API exposes only masked flags (`has_token`, `has_bot_token`);
  secrets never get into the event feed, logs, webhooks, or API responses.
  An empty node token in `PUT /api/settings` preserves the previous one; `clear_bot_token` erases the bot token.
- **Cluster gateway**: first local console authorization, then proxying with the node token;
  `Authorization`, `X-SIL-Token`, `X-SIL-Node`, `?node=` are removed from the outgoing request;
  `X-SIL-Cluster: 1` is added. Endpoints `/api/settings`, `/api/settings/test-notify`,
  `/api/nodes/test`, `/api/cluster` — always local.
- **Telegram**: commands only from the owner (explicit `chat_id`), messages older than 120 s
  are ignored. Delivery errors are not published to the event feed — a failing webhook
  must not generate events and feed itself.
- **Browser**: CSP on the console page, `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: no-referrer`. Do not weaken security headers.

## 5. Language of comments and API errors

- Go comments, orchestrator event messages, and API error texts — **in Russian**
  (example: `ErrNotFound = errors.New("локация не найдена")`).
- Errors are wrapped via `fmt.Errorf("%w: …", ErrInvalid, …)`; HTTP codes are mapped
  centrally in `errStatus` — don't scatter statuses across handlers.
- Identifiers, JSON fields, and API paths — in English. User documentation
  is bilingual — see the `jocray-docs-style` skill.