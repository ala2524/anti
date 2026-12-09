# anti

Multi-account CLI for [Antigravity](https://antigravity.google/) products:

- **Antigravity CLI** (`agy`)
- **Antigravity IDE**
- **Antigravity** desktop

Manage Google accounts, quotas, and session switching from a single static binary. Own encrypted local store — no other apps required for login or account management.

**Module:** [`github.com/ala2524/agyred`](https://github.com/ala2524/agyred)  
*(Maintained by [@ala2524](https://github.com/ala2524), previously `agyred` / `agm`. The CLI binary is `anti`, while the Go module and repository URL remain `github.com/ala2524/agyred`.)*

---

## Install

```bash
go install github.com/ala2524/agyred@latest
```

*(Note: `go install` places the binary under `$(go env GOPATH)/bin` named `agyred`; build from a clone with `-o anti` to install it as `anti`.)*

Or from a clone of this repository:

```bash
git clone https://github.com/ala2524/agyred.git
cd agyred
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

*(Note: `agyred` and `agm` are registered as command aliases for complete backward compatibility)*

### Environment

| Variable | Purpose |
|----------|---------|
| `ANTI_DATA_DIR` | Data directory (default `~/.antigravity-agent`) |
| `ANTI_DB_PATH` | Full path to `cloud_accounts.db` |
| `AGYRED_DATA_DIR` | Backward-compatible alias for `ANTI_DATA_DIR` |
| `AGYRED_DB_PATH` | Backward-compatible alias for `ANTI_DB_PATH` |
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
anti login
# alias: anti add
```

1. Listens on `http://localhost:8888` (falls back through `8892` if busy)
2. Opens the browser for Google consent (offline access + refresh token)
3. Stores encrypted tokens and a quota snapshot locally

Run once per Google account.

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
| `agy` (`cli`) | Antigravity CLI | Write OS credential store only (no GUI process restart) |
| `ide` | Antigravity IDE | Inject OAuth into `state.vscdb`, restart IDE if found |
| `all` (default) | All surfaces | Applies `agy` → `ide` |

```bash
anti switch work --target agy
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
anti info you@gmail.com         # per-model quotas
anti status                     # active account snapshot
anti refresh you@gmail.com
anti refresh-all
anti validate                   # refresh expired tokens only
anti sync                       # local DB vs IDE vs CLI credentials
anti doctor                     # diagnostics
anti watch --interval 15        # live list
anti remove you@gmail.com       # add -y/--yes to skip confirmation
anti auto-switch --min 40 --model claude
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
2. Environment variables (`ANTI_DATA_DIR`, `AGYRED_DATA_DIR`, `AGM_DATA_DIR`, `ANTIGRAVITY_AGENT_DIR`)
3. `--portable` — forces `<exe_dir>/data/` (or `data_dir` from `anti-config.json` if configured)
4. Auto-detection next to the executable:
   - `anti-config.json`: uses `data_dir` (default `"data"`) relative to `<exe_dir>`, or skips portable mode if `"portable": false`
   - `anti.portable` marker file, or existing `data/cloud_accounts.db` / `data/.mk` → `<exe_dir>/data/`
   - `cloud_accounts.db` directly beside the executable → `<exe_dir>/`
5. Default `~/.antigravity-agent/`

When Portable Mode or `--data-dir` is active, `anti` enforces strict isolation and never falls back to `~/.antigravity-agent/` or legacy directories. `anti init`, `anti status`, and `anti doctor` display the active mode (`portable` or `standard`) and directory.

---

## Desktop GUI (`anti-gui.exe`)

`anti-gui.exe` is a pure-Go standalone desktop control panel (zero external runtime dependencies) that wraps `anti.exe` with an app-mode local UI:

- **Dynamic `--help` buttons & forms** — executes `anti --help` and `anti <cmd> --help` live to generate categorized command buttons, positional argument fields, flag inputs, and confirmation toggles (`-y`) automatically as commands evolve
- **Live terminal output** — streams real-time command output with Stop, Copy, and Clear controls
- **Account suggestions** — reads `anti list` for quick account selection
- **Portable folder management** — inspects `anti-config.json`, `anti.portable`, `data/cloud_accounts.db`, `.mk`, and `aliases.json`, toggles portable config, and opens the active data folder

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

- Tokens encrypted at rest with **AES-256-GCM** (`anti_enc_v1:…`, also transparently decrypts legacy `agyred_enc_v1:…` and `agm_enc_v1:…`)
- Master key in `.mk` — keep `~/.antigravity-agent` private (`0700` / `0600`)
- Do not commit `.mk`, databases, or export files
- Uses the public Antigravity OAuth client (same as the official apps)

---

## Command reference

| Command | Description |
|---------|-------------|
| `init` | Create data dir, key, and empty DB |
| `login` / `add` | Browser OAuth |
| `import-cli` / `import-agy` | Import from agy credential store |
| `import-ide` | Import from IDE database |
| `list` / `ls` | List accounts |
| `info` / `status` | Details / snapshot |
| `switch` | Apply account to product surface(s) |
| `refresh` / `refresh-all` / `validate` | Tokens & quotas |
| `sync` / `doctor` | Status & diagnostics |
| `remove` / `rm` | Delete local account |
| `alias` / `unalias` | Shortcuts |
| `export` / `import-backup` | Backup |
| `auto-switch` | Best quota account |
| `watch` | Live monitoring |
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
.\scripts\build-release.ps1 -Version v1.0.0
# Optional flags: -OutDir dist -SkipZip
```

```plaintext
.
├── main.go
├── go.mod                 # module github.com/ala2524/agyred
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
