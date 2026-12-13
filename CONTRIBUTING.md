# Contributing to SIL Cloud

Thanks for considering a contribution! **SIL Cloud** is a personal micro-orchestrator by [JOCRAY Lab](https://jocray.ru): one static Go binary, an embedded console and honest isolation boundaries. We keep it small, fast and dependency-free — contributions that preserve that spirit are the best kind.

## Ways to Contribute

- **Report bugs** — something crashes, leaks or behaves differently from the docs.
- **Suggest features** — a scenario from your personal cloud that SIL Cloud should cover.
- **Improve documentation** — fixes and clarifications in both languages (`docs/en`, `docs/ru`).
- **Send code** — bug fixes, small focused improvements, platform fallbacks.

## Reporting Bugs

Open an issue using the **Bug report** template and include:

1. `sil-cloud version` output and the platform (`uname -sm`; Android/Termux version if applicable).
2. Daemon launch flags and environment — **redact tokens**.
3. Steps to reproduce, expected behavior and actual behavior.
4. Location logs (`sil-cloud logs <slug> -n 200`), daemon stdout and the event feed if relevant.

**Never paste real secrets**: contents of `daemon.json` / `settings.json`, bot tokens, node tokens. Replace them with placeholders.

## Suggesting Features

Use the **Feature request** template. Describe the personal-cloud scenario first (what device, what project, what pain), then the proposed behavior. Keep the scope in mind:

- SIL Cloud is **not** a Docker/Kubernetes replacement — no images, namespaces or hard cgroup quotas are planned.
- The isolation story stays honest: observable quotas for trusted code.
- Every proposal must fit the standard-library-only rule below.

## Security Issues

Please do **not** open a public issue for vulnerabilities. Use GitHub's private **"Report a vulnerability"** flow (Security advisories) on the repository. Include a reproduction with placeholder secrets only; we will coordinate a fix and a disclosure timeline with you.

## Development Setup

Requirements: **Go 1.22+** and Git. To actually run locations you need Linux (or Android/Termux) — on macOS/Windows the project compiles and the console/API work, but process launch is a deliberate stub.

```bash
# 1. Fork the repository on GitHub, then:
git clone https://github.com/<your-username>/sil-cloud.git
cd sil-cloud
git checkout -b feat/my-change

# 2. Build and run a local daemon
go build -o sil-cloud ./cmd/sil-cloud
./sil-cloud serve --data ./tmp-data --listen 127.0.0.1:8080 --token dev-token
```

Open `http://127.0.0.1:8080/`, press **Demo** and make sure the demo location starts, logs and opens via `/loc/demo/`. That is your smoke test.

The package map and architecture are described in [docs/en/0.md](docs/en/0.md) (Russian: [docs/ru/0.md](docs/ru/0.md)).

## The Golden Rule: Standard Library Only

- `go.mod` must contain **only** the module path and the Go version — **zero external dependencies**.
- Everything builds with `CGO_ENABLED=0`, including the `linux/amd64` and `linux/arm64` cross-builds.
- The console (`app/static`) is vanilla JS/CSS embedded via `embed` — no CDN, no npm, no frameworks. The website (`web/`) follows the same rule.
- If a feature seems to require a dependency, open an issue first and propose a standard-library design. This constraint is a feature of the project, not an accident.

## Code Style

- Run `gofmt` before committing; keep packages small and split by concern (see `internal/api`, `internal/manager`, `internal/notify` for the file-per-concern pattern).
- Follow the existing conventions: Go comments and API error messages are in Russian; user-facing documentation is bilingual (`docs/en` + `docs/ru`), website strings use `data-ru` / `data-en`.
- Platform-specific code lives behind build tags (`*_linux.go` / `*_other.go`) with graceful non-Linux fallbacks.
- Preserve the security invariants: safe relative paths and symlink checks, atomic config writes, `0600` for secret files, constant-time token comparison, no auto-start of imported code.

## Before Opening a Pull Request

Run the same checks CI runs:

```bash
gofmt -l .
go vet ./...
go build ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sil-cloud
./sil-cloud version
./sil-cloud help
```

Checklist:

- [ ] `go vet ./...` and `go build ./...` pass; the arm64 cross-build succeeds.
- [ ] The demo location still starts, stops and restarts; live logs and the `/loc/<slug>/` proxy work.
- [ ] If you touched `internal/proc` or `internal/hostinfo`, test on Termux if you can — `/proc` fallbacks matter there.
- [ ] Documentation updated in **both** languages when behavior changes; a `CHANGELOG.md` entry added.
- [ ] No new dependencies in `go.mod`; no real tokens in diffs, logs or screenshots.

## Commit & PR Guidelines

- Write concise, imperative commit messages ("add node latency to cluster summary").
- One focused change per pull request; link related issues.
- Describe what changed, why, and how you tested it (platform, steps, results).
- Keep PRs reviewable: prefer a small series of clear commits over one large sweep.

## License

By contributing, you agree that your contributions are licensed under the [MIT License](LICENSE) that covers the project.