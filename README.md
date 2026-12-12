# anti

Multi-account CLI (`anti`), standalone desktop control panel (`anti-gui`), and local OpenAI/Anthropic-compatible API Gateway (`v1.2.1`) for [Antigravity](https://antigravity.google/) and multi-provider coding workflows:

- **Antigravity CLI** (`agy`)
- **Antigravity IDE**
- **Antigravity** Desktop 2.0
- **Local API Gateway** (`127.0.0.1:20128/v1` — OpenAI & Anthropic protocols, Codex OAuth workspaces, Antigravity ACP bridge, Smart Combos, and OpenAI-compatible providers)

Manage accounts, live quotas, session switching, and local API routing from pure-Go static binaries backed by an AES-256-GCM encrypted SQLite store — zero external runtime dependencies.

**Module:** [`github.com/ala2524/anti`](https://github.com/ala2524/anti)  
*(Maintained by [@ala2524](https://github.com/ala2524))*

---

## Key Features (`v1.0` → `v1.2.1`)

- **Antigravity Multi-Account & ACP Bridge** — Google OAuth (`anti login`), OS credential store + `state.vscdb` switching across `agy` CLI, IDE, and Desktop 2.0, plus pooled `agy acp` stdio sessions (hidden Windows console, auto-respawn, and live active-model session monitoring in `anti-gui`).
- **Model-Group-Aware Quota Routing** — Evaluates `Gemini Models` and `Claude & GPT Models` quota groups independently so an exhausted Gemini bucket never blocks available Claude/GPT capacity (and vice versa).
- **Opt-in Safe Antigravity Auto-Switch** — Off by default; when enabled via GUI or `ANTI_ANTIGRAVITY_AUTO_SWITCH=true`, automatically switches `agy` to the highest-remaining healthy alternate account on pre-exhaustion or `429` (`credstore.lock`, stale ACP teardown, audit log, strict 3-switches/hour safety cap, skipping `blocked`/`validation_required`/`reauth_required`/cooldown accounts).
- **Pre-Exhaustion Quota Shield** — Passively reads `x-codex-*` response quota headers and enforces a configurable minimum quota floor (`quota_shield_pct`, default `5%`) so traffic shifts to backup workspaces/providers before official accounts hit `0%` send-lock.
- **Windows System Tray & Single-Instance Mode** — Pure-Go Win32 system tray (`--tray`, Open Panel, Start/Stop Gateway, Quit) with single-instance focus/activation so the local gateway keeps running without open browser tabs.
- **Smart Combos & Fast-Lane Orchestration** — Reusable `combo/<name>` model chains supporting `fallback` and `smart_orchestrate` (complexity + quota-aware ordering across `plan`, `code`, `debug`, and `fast` roles), click-to-add step builder, and `Fast-Lane` lightweight prompt offloading.
- **Codex Multi-Workspace Pool & Anti-Ban Routing** — Connect Codex OAuth via browser profile/incognito PKCE (or `anti provider import-codex-cli`), discover shared workspaces (`ChatGPT-Account-ID`), and route with `sticky_drain` (quota-ordered workspace pinning until cooldown/threshold) or `pinned` / `quota_aware` / `round_robin` / `fallback` modes.
- **OpenAI & Anthropic Local Gateway + `anti launch`** — Serves `/v1/models`, `/v1/chat/completions`, `/v1/responses`, and `/v1/messages` with controlled local `anti_sk_...` keys (sliding-window RPM + UTC daily limits) and one-command tool launching (`anti launch claude|codex|opencode|zcode`).
- **Hardened Security & Portable Isolation** — AES-256-GCM at-rest encryption (`anti_enc_v1:` + legacy `agm_enc_v1:`), loopback-only GUI/proxy binding, session CSRF protection (`X-Anti-Token`), SSRF guards, cross-process `credstore.lock`, singleflight token refresh, circuit breakers, 1-click portable `data/` migration, and encrypted `.zip` backups.

---

## Install

```bash
go install github.com/ala2524/anti@latest
```

Or build from source (**Go 1.26+**; works on **Windows**, **macOS**, and **Linux**):

```bash
git clone https://github.com/ala2524/anti.git
cd anti
go build -o anti .
go build -o anti-gui ./cmd/anti-gui
# optional: install to PATH
cp anti ~/.local/bin/anti
cp anti-gui ~/.local/bin/anti-gui
```

On Windows, build the GUI control panel without a background console window:

```powershell
go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui
```

Prebuilt Windows portable bundles (`anti-v1.2.1-windows-amd64.zip`) are also published on [GitHub Releases](https://github.com/ala2524/anti/releases).

### Environment

| Variable | Purpose |
|----------|---------|
| `ANTI_DATA_DIR` | Data directory (default `~/.antigravity-agent`) |
| `ANTI_DB_PATH` | Full path to `cloud_accounts.db` |
| `ANTI_ANTIGRAVITY_AUTO_SWITCH` | Override opt-in Antigravity auto-switch (`true` \| `false`) |
| `AGM_DATA_DIR` | Legacy alias for `ANTI_DATA_DIR` |
| `AGM_DB_PATH` | Legacy alias for `ANTI_DB_PATH` |
| `ANTIGRAVITY_AGENT_DIR` | Legacy alias for agent data directory |

---

## Quick start

```bash
anti init                          # create local store (also automatic)
anti login                         # add a Google account via browser OAuth
anti list
anti switch you@gmail.com --target agy
```

---

## Adding accounts

### Browser OAuth (recommended)

```bash
anti login                         # interactive Google OAuth
anti login you@gmail.com           # pre-fill email via Google login_hint (aliases also work)
anti login you@gmail.com --tier pro
# alias: anti add
```

1. Listens on `http://localhost:8888` (falls back through `8892` if busy)
2. Opens the browser for Google consent (offline access + refresh token)
3. Stores encrypted tokens, detected plan tier, and a quota snapshot locally

You can also pre-register a roster without passwords (`anti register you@gmail.com --tier plus`) to track pending accounts before signing in. Run `anti login` once per Google account.

### Import an existing Antigravity session

| Command | Source |
|---------|--------|
| `anti import-cli` | OS credential store used by **agy** |
| `anti import-ide` | Antigravity IDE `state.vscdb` |

Imports the **currently active** session only. For additional accounts, use `anti login` or switch the product session and import again.

### Backup / restore

```bash
anti export accounts_backup.json
anti import-backup accounts_backup.json
```

Exports keep fields **encrypted**. Restoring on another machine needs the same master key (`.mk`). Prefer `anti login` on a fresh machine.

---

## Switching accounts

```bash
anti switch <email|alias|partial> [--target agy|ide|all]
```

| Target | Product | Behavior |
|--------|---------|----------|
| `agy` (`cli`) | Antigravity CLI | Write OS credential store only (no GUI process restart; add `--no-sync` to skip live `agy usage` refresh) |
| `ide` | Antigravity IDE / 2.0 Desktop | Inject OAuth into `state.vscdb` (or update OS credential store for Antigravity 2.0), restart app if found |
| `all` (default) | All surfaces | Applies `agy` → `ide` |

```bash
anti switch work --target cli --no-sync
anti switch you@gmail.com -t ide
anti switch personal --target=all
```

Expired access tokens are refreshed automatically when a refresh token is available.

### Aliases

```bash
anti alias work you@gmail.com
anti switch work --target agy
anti alias          # list
anti unalias work
```

---

## Everyday usage

```bash
anti version                    # CLI version, commit, and build date
anti list                       # accounts + quota summary (tags: cli / ide)
anti list --json --live         # structured JSON with live 5h/weekly limits from `agy usage --json`
anti info you@gmail.com         # per-model and 5h/weekly quotas
anti status                     # active account snapshot
anti tier you@gmail.com pro     # set plan tier (ultra|pro|student|plus|free|clear)
anti refresh you@gmail.com
anti refresh-all
anti validate                   # refresh expired tokens and report pending/reauth accounts
anti sync                       # local DB vs IDE vs CLI credentials
anti doctor                     # diagnostics (CLI, IDE/2.0, store, DB)
anti watch --interval 60        # live list (min 60s)
anti remove you@gmail.com       # add -y/--yes to skip confirmation
anti auto-switch --min 40 --group claude --prefer-tier
anti warmup --group claude --dry-run   # opt-in paced initializer (middle-high risk; requires --delay >= 30s)
```

---

## Data directory & Portable Mode

Default: **`~/.antigravity-agent/`**

```plaintext
~/.antigravity-agent/
├── cloud_accounts.db    # SQLite (encrypted token/quota fields + settings)
├── .mk                  # AES-256 master key as hex (mode 0600)
└── aliases.json         # optional shortcuts
```

Created automatically on first use.

### Portable Mode

Run `anti` and `anti-gui.exe` completely self-contained from a folder or USB drive without reading or writing `~/.antigravity-agent/`:

```plaintext
anti-v1.2.1-windows-amd64/
├── anti.exe
├── anti-gui.exe
├── anti.portable        # marker file enabling portable mode
├── anti-config.json     # {"portable": true, "data_dir": "data"}
└── data/
    ├── cloud_accounts.db
    ├── .mk
    └── aliases.json
```

Data directory resolution precedence (highest to lowest):

1. `--data-dir <path>` — explicit directory override on any command
2. Environment variables (`ANTI_DATA_DIR`, `AGM_DATA_DIR`, `ANTIGRAVITY_AGENT_DIR`)
3. `--portable` — forces `<exe_dir>/data/` (or `data_dir` from `anti-config.json` if configured)
4. Auto-detection next to the executable:
   - `anti-config.json`: uses `data_dir` (default `"data"`) relative to `<exe_dir>`, or skips portable mode if `"portable": false`
   - `anti.portable` marker file, or existing `data/cloud_accounts.db` / `data/.mk` → `<exe_dir>/data/`
   - `cloud_accounts.db` directly beside the executable → `<exe_dir>/`
5. Default `~/.antigravity-agent/`

When Portable Mode or `--data-dir` is active, `anti` enforces strict isolation and never falls back to `~/.antigravity-agent/` or legacy directories. `anti init`, `anti status`, and `anti doctor` display the active mode (`portable` or `standard`) and directory.

---

## Desktop GUI (`anti-gui.exe`)

`anti-gui.exe` is a pure-Go standalone desktop control panel (zero external runtime dependencies) with an embedded React + TypeScript + Tailwind UI:

- **Antigravity Workspace** — Setup & Windows `PATH` installer, portable `data/` migration & `.zip` backups, tier-sorted account cards with live 5h/weekly usage rings, 1-click CLI/IDE switch, usage/log analytics, and dynamic `--help` Command Center.
- **API Gateway Workspace** — Manage OpenAI Codex OAuth + multi-workspace pools, Google Antigravity (`agy acp`) with grouped quota windows + live ACP session/model viewer + opt-in auto-switch, OpenAI-compatible providers (`openrouter`, `deepseek`, `groq`, `mistral`, `xai`, `together`, `ollama`, `lmstudio`, or custom `base_url`), `anti_sk_...` keys, Quota Shield (`quota_shield_pct`), Smart Combos, and live request/token/cost dashboards.
- **Background System Tray & Safety Sync** — Run quietly via `--tray` (Win32 tray menu), synchronize live Antigravity IDE/2.0 process state, and enforce risk badges, 429 cooldowns, token reuse, and opt-in `warmup` pacing (`--delay >= 30s`).

```powershell
.\anti-gui.exe                       # auto-detect anti.exe + portable config, open app window
.\anti-gui.exe --tray                # start minimized in Windows System Tray
.\anti-gui.exe --no-open --port 9090 # serve on 127.0.0.1:9090 without launching browser
.\anti-gui.exe --portable            # force portable mode
.\anti-gui.exe --data-dir D:\anti-db # use explicit data directory
.\anti-gui.exe --anti-path .\anti.exe
```

---

## How switching works

```plaintext
  anti login / import-*
           │
           ▼
   ~/.antigravity-agent/
     cloud_accounts.db
           │
           │  anti switch --target …
     ┌─────┴─────┐
     ▼           ▼
    agy         IDE
  keychain     vscdb
```

- **Credential store** — macOS Keychain (`gemini` / `antigravity`), Linux `secret-tool`, Windows Credential Manager
- **SQLite** — unified OAuth entry in Antigravity `state.vscdb` (`antigravityUnifiedStateSync.oauthToken`)

---

## Platform notes

| OS | Credential store |
|----|------------------|
| macOS | Keychain via `security` |
| Linux | `secret-tool` (libsecret) |
| Windows | Credential Manager (`gemini:antigravity`) |

Restarting IDE/desktop after `switch` is best-effort. Token injection still applies if the executable is not found.

---

## Security

- Tokens & gateway credentials encrypted at rest with **AES-256-GCM** (`anti_enc_v1:…`, also transparently decrypts legacy `agm_enc_v1:…`)
- Master key in `.mk` — keep `~/.antigravity-agent` private (`0700` / `0600`)
- Do not commit `.mk`, databases, or export files
- Loopback-only GUI & proxy (`127.0.0.1`) with session CSRF tokens (`X-Anti-Token`) and SSRF host validation

---

## Modular API Gateway (`127.0.0.1:20128/v1`)

Run a local OpenAI- & Anthropic-compatible gateway across Antigravity ACP, OpenAI Codex OAuth workspaces, and OpenAI-compatible providers:

```bash
# 1. Connect OpenAI Codex via email + browser profile / incognito PKCE OAuth
anti provider add-codex you@gmail.com
anti provider workspaces you@gmail.com
anti provider set-workspace you@gmail.com <workspace_id>

# Or import an active ~/.codex/auth.json session
anti provider import-codex-cli

# 2. Or add any OpenAI-compatible provider (OpenAI, OpenRouter, DeepSeek, Groq, Ollama, LM Studio, custom)
anti provider presets
anti provider add openrouter --name work-or --api-key <key>
anti provider add ollama --name local-ollama --models qwen2.5-coder
anti provider test work-or

# 3. Create controlled local API keys (`anti_sk_...`) and named model combos
anti key create --name cursor-work --mode sticky_drain --rpm 20 --daily-limit 300 --min-quota 10
anti combo create --name smart-mix --strategy smart_orchestrate --steps "codex/gpt-5.6-sol,antigravity/claude-sonnet-5-5-medium"

# 4. Run the local OpenAI & Anthropic gateway and launch clients directly
anti proxy start --port 20128
anti proxy test --key anti_sk_... --model combo/smart-mix
anti launch claude --key anti_sk_... --model combo/smart-mix
```

- **Endpoints:** `/v1/models`, `/v1/chat/completions`, `/v1/responses`, `/v1/messages` (Anthropic Messages API bridge).
- **Routing modes:** `pinned` (default — strictly pinned connection/workspace), `sticky_drain` (highest-quota workspace pinned until threshold/cooldown), `quota_aware`, `round_robin`, and `fallback` (priority-ordered failover on 429/overload cooldown).
- **Guardrails:** model-group-aware Antigravity routing, opt-in 3/hr auto-switch, pre-exhaustion quota shield (`quota_shield_pct`), single-flight OAuth refresh mutex, circuit breakers, sliding-window RPM + UTC daily request limits, and metadata-only usage logs (`proxy_usage_logs`).

---

## Command reference

| Command | Description |
|---------|-------------|
| `init` | Create data dir, key, and empty DB |
| `login` / `add` | Browser OAuth (`anti login [email] [--tier ...]`) |
| `register` | Pre-register email(s) without password for OAuth tracking |
| `import-cli` / `import-agy` | Import from agy credential store |
| `import-ide` | Import from IDE database |
| `list` / `ls` | List accounts (`--json`, `--live`) |
| `info` / `status` | Details / snapshot |
| `switch` | Apply account to product surface(s) (`cli\|agy\|ide\|all`) |
| `tier` | Assign or clear plan tier (`ultra\|pro\|student\|plus\|free\|clear`) |
| `refresh` / `refresh-all` / `validate` | Tokens & quotas |
| `sync` / `doctor` | Status & diagnostics |
| `remove` / `rm` | Delete local account |
| `alias` / `unalias` | Shortcuts |
| `export` / `import-backup` | Backup |
| `auto-switch` | Best quota account (`--group`, `--prefer-tier`) |
| `warmup` | Opt-in paced weekly cycle initializer (middle-high risk) |
| `watch` | Live monitoring (`--interval >= 60`) |
| `provider` | Manage Codex OAuth workspaces & OpenAI-compatible providers |
| `key` | Create, pause, resume, revoke, and audit local `anti_sk_...` keys |
| `combo` | Create, inspect, and test `combo/<name>` model chains |
| `proxy` | Run/inspect local `127.0.0.1:20128/v1` OpenAI/Anthropic gateway |
| `launch` | Launch CLI clients (`claude`, `codex`, `opencode`, `zcode`) pre-wired to the gateway |
| `version` | Print version, commit, and build date |
| `help` | Help |

Global flags: `--portable`, `--data-dir <path>`.

---

## Troubleshooting

| Issue | Fix |
|-------|-----|
| Missing database / master key | `anti init` or `anti login` |
| OAuth never completes | Free ports `8888`–`8892`; allow localhost |
| `import-cli` fails | Sign into `agy` once, or use `anti login` |
| IDE switch finds no DB | Open Antigravity IDE once |
| Empty quotas | `anti refresh <email>` |
| Expired tokens | `anti validate` |

```bash
anti doctor
```

---

## Development

```bash
go test ./...
go vet ./...
go build -o anti .
go build -o anti-gui ./cmd/anti-gui
```

### Local Windows Release Build

Build a self-contained Windows `amd64` portable release bundle (`dist/anti-<Version>-windows-amd64/` and `dist/anti-<Version>-windows-amd64.zip`) from PowerShell 5.1+:

```powershell
.\scripts\build-release.ps1 -Version v1.2.1
# Optional flags: -OutDir dist -SkipZip
```

```plaintext
.
├── main.go
├── go.mod                 # module github.com/ala2524/anti
├── cmd/
│   ├── root.go            # CLI commands & global flags
│   └── anti-gui/          # pure-Go standalone desktop control panel + tray
├── desktop/               # React 18 + TypeScript + Vite + Tailwind GUI source
├── internal/
│   ├── api/               # OAuth, refresh, live quota
│   ├── apikey/            # local anti_sk_ auth, RPM & daily policy
│   ├── browser/           # Chromium profile & incognito launcher
│   ├── credstore/         # OS credential store
│   ├── crypto/            # master key + AES-256-GCM
│   ├── db/                # SQLite + IDE inject + gateway/usage stores
│   ├── device/            # device verification helpers
│   ├── paths/             # standard & portable data paths
│   ├── process/
│   ├── proto/
│   ├── provider/          # Codex OAuth pool, Antigravity ACP & OpenAI-compat adapters
│   ├── proxy/             # 127.0.0.1:20128 gateway, router, quota shield & auto-switch
│   ├── target/            # agy | ide | all
│   ├── version/           # build-time version metadata
│   └── aliases/
├── scripts/
│   └── build-release.ps1  # Windows portable release packager
└── README.md
```

---

## License

MIT License - See [LICENSE](./LICENSE) in this repository.
