# anti

Multi-account CLI for [Antigravity](https://antigravity.google/) products:

- **Antigravity CLI** (`agy`)
- **Antigravity IDE**
- **Antigravity** desktop

Manage Google accounts, quotas, and session switching from a single static binary. Own encrypted local store — no other apps required for login or account management.

**Module:** [`github.com/ala2524/anti`](https://github.com/ala2524/anti)  
*(Maintained by [@ala2524](https://github.com/ala2524))*

---

## Install

```bash
go install github.com/ala2524/anti@latest
```

Or from a clone of this repository:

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

Requires **Go 1.26+** to build. Runs on **macOS**, **Linux**, and **Windows**.

```bash
anti help
anti version
```

### Environment

| Variable | Purpose |
|----------|---------|
| `ANTI_DATA_DIR` | Data directory (default `~/.antigravity-agent`) |
| `ANTI_DB_PATH` | Full path to `cloud_accounts.db` |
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
anti-v1.0.0-windows-amd64/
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

`anti-gui.exe` is a pure-Go standalone desktop control panel (zero external runtime dependencies) with an embedded React + TypeScript + Tailwind UI that wraps `anti.exe`:

- **Priority-ordered workflow** — `1. Kurulum & PATH` (one-click Windows User `PATH` setup & uninstall + portable folder controls), `2. Hesaplar & View Usage` (tier-sorted account list, live 5h & weekly usage/reset timers, 1-click CLI/IDE switch, passwordless account pool & sequential OAuth login), `3. Komut Merkezi` (dynamic `--help` buttons, parameter forms, live streaming terminal with Stop/Copy/Clear), and `4. Takma Ad & Yedek` (aliases + full `.zip` portable backup)
- **Top-level `API Gateway` workspace tab** — switch between `Antigravity` and `API Gateway` from the titlebar to manage OpenAI Codex OAuth + multi-workspace (`ChatGPT-Account-ID`) connections, any OpenAI-compatible provider (`openai`, `openrouter`, `deepseek`, `groq`, `mistral`, `xai`, `together`, `ollama`, `lmstudio`, or custom `base_url`), controlled local `anti_sk_...` API keys, and the `127.0.0.1:20128/v1` proxy server
- **Live Antigravity open/close sync** — monitors Antigravity IDE/2.0 process state every ~2s so manual open/close stays synchronized with GUI controls, and prompts before restarting an open IDE
- **Safety guardrails & risk badges** — displays clear risk badges (`En Güvenli`, `Düşük Risk`, `Orta Risk`, `Orta-Yüksek Risk`), enforces 429 cooldowns & token reuse, and keeps opt-in `anti warmup` collapsed by default with `--delay >= 30s` pacing

```powershell
.\anti-gui.exe                       # auto-detect anti.exe + portable config, open app window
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

- Tokens encrypted at rest with **AES-256-GCM** (`anti_enc_v1:…`, also transparently decrypts legacy `agm_enc_v1:…`)
- Master key in `.mk` — keep `~/.antigravity-agent` private (`0700` / `0600`)
- Do not commit `.mk`, databases, or export files
- Uses the public Antigravity OAuth client (same as the official apps)

---

## Modular API Gateway (Codex OAuth + Workspaces + OpenAI-Compatible Providers)

Alongside Antigravity (`agy` / IDE / Desktop 2.0), `anti` includes a localhost-only (`127.0.0.1:20128/v1`) OpenAI-compatible API Gateway with AES-256-GCM encrypted credential storage:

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

# 3. Create controlled local API keys (`anti_sk_...`)
anti key create --name cursor-work --mode pinned --connection you@gmail.com --rpm 20 --daily-limit 300 --min-quota 10
anti key list
anti key pause cursor-work

# 4. Run the local OpenAI-compatible proxy (`/v1/models`, `/v1/chat/completions`, `/v1/responses`)
anti proxy start --port 20128
anti proxy test --key anti_sk_... --model codex/gpt-5.6-sol
```

- **Routing modes:** `pinned` (default — strictly pinned connection/workspace, no silent failover), `quota_aware`, `round_robin`, and `fallback` (priority-ordered failover across Codex and OpenAI-compatible providers on 429/overload cooldown).
- **Safety guardrails:** single-flight mutex around rotating Codex refresh tokens, automatic 429/SSE-overload cooldowns, sliding-window RPM + UTC daily request limits, and metadata-only usage logs (`proxy_usage_logs`).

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
| `proxy` | Run/inspect local `127.0.0.1:20128/v1` OpenAI-compatible gateway |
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
.\scripts\build-release.ps1 -Version v1.0.3
# Optional flags: -OutDir dist -SkipZip
```

```plaintext
.
├── main.go
├── go.mod                 # module github.com/ala2524/anti
├── cmd/
│   ├── root.go            # CLI commands & global flags
│   └── anti-gui/          # pure-Go standalone desktop control panel
├── internal/
│   ├── api/               # OAuth, refresh, quota
│   ├── credstore/         # OS credential store
│   ├── crypto/            # master key + AES-GCM
│   ├── db/                # SQLite + IDE inject
│   ├── paths/             # standard & portable data paths
│   ├── process/
│   ├── proto/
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
