<!-- ackit:managed:start (codex) -->
# ACKit canonical workflow

- Docs-first, task-first: keep one active task under docs/tasks/ with a single `[~]` checklist item.
- Complete tasks only with recorded evidence; then continue with the next dependency-ready task.
- Prefer ACKit MCP for project queries. Use the repository-built CLI for operations the active profile does not expose.
- Run `ackit doctor` and `ackit scan --ci` as standing quality gates.
- Offline-first: never send repository content to external services.
<!-- ackit:managed:end (codex) -->

## Project Overview (`anti` / `github.com/ala2524/anti`)

Multi-account CLI (`anti`) and standalone pure-Go desktop GUI (`anti-gui`) for Antigravity products (CLI `agy`, IDE, and Desktop 2.0).

### Repository Map

- `main.go`, `cmd/` — Cobra CLI entrypoints (`root.go`, `accounts.go`, `setup.go`, `verify_account.go`, `verify_device.go`, `warmup.go`, `extras.go`, `gateway.go`) and tests.
- `cmd/anti-gui/` — Pure-Go desktop control panel (`runner.go`, `gateway_handlers.go`, `help_parser.go`, `path_env*.go`, `browser.go`) embedding compiled UI assets from `cmd/anti-gui/ui/`.
- `internal/` — Core packages: `api` (OAuth/quota/usage), `apikey` (local `anti_sk_...` auth & RPM/daily policy), `browser` (Chromium profile/incognito launcher), `credstore` (OS keychain/Credential Manager), `crypto` (AES-256-GCM + `.mk`), `db` (SQLite + `state.vscdb` injection + `gateway_store.go`), `device`, `paths` (standard & portable isolation), `process`, `proto`, `provider` (pluggable `codex_oauth` + `openai_compat` adapters), `proxy` (`127.0.0.1:20128` OpenAI-compatible gateway + router), `target` (`agy|ide|all`), `version`, `aliases`.
- `desktop/` — React 18 + TypeScript + Vite + Tailwind CSS source for `anti-gui`.
- `scripts/build-release.ps1` — Windows `amd64` portable release packager.

### Build & Verification Commands

- Go verification:
  - `go mod verify`
  - `go vet ./...`
  - `go test ./...`
  - `go build -o anti .`
  - `go build -o anti-gui ./cmd/anti-gui` (Windows GUI without console: `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`)
- Desktop frontend (`desktop/`):
  - `npx tsc --noEmit`
  - `npm run build` (when changing `desktop/src/`, sync built output to `cmd/anti-gui/ui/`)
- ACKit quality gates:
  - `ackit doctor`
  - `ackit task doctor`
  - `ackit scan --ci`
  - `ackit readiness`

### Engineering & Security Rules

1. **Secrets & encrypted data**: Never commit `.mk`, `*.db`, `*.db-*`, OAuth tokens, or exported backup files. Preserve AES-256-GCM encryption (`anti_enc_v1:`) and legacy `agm_enc_v1:` decryption compatibility.
2. **Portable mode isolation**: When `--portable`, `--data-dir`, `anti.portable`, or `anti-config.json` is active, never fall back to `~/.antigravity-agent/` or legacy directories.
3. **Cross-platform builds**: Keep OS-specific code behind build tags (`*_windows.go`, `*_unix.go`, `*_darwin.go`, `*_other.go`) so `ubuntu-latest`, `macos-latest`, and `windows-latest` CI jobs stay green.
4. **Safety guardrails**: Preserve 429 cooldowns, token reuse, and opt-in `warmup` pacing (`--delay >= 30s`).
5. **Context hygiene**: Do not edit generated bundles in `cmd/anti-gui/ui/` directly; edit `desktop/src/` and rebuild. Keep `AGENTS.md` concise and use `ackit pack --task <id>` for scoped agent context.
6. **Task & verification discipline**: Track work in `docs/tasks/active/` using `ackit task`, keep one `[~]` active item at a time, record command evidence in Completion notes before marking `[x]`, and archive completed tasks.

