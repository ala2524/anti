---
id: "TASK-0015"
title: "Update Codex GPT-6 model defaults, add OpenAI-Beta header to live model discovery, and show live models cleanly in Combo picker"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Update Codex GPT-6 model defaults, add OpenAI-Beta header to live model discovery, and show live models cleanly in Combo picker.

## Scope

- Update `codex` built-in `DefaultModels` in `internal/provider/registry.go` to include the current GPT-6 lineup (`gpt-6.2-sol`, `gpt-6.1-sol`, `gpt-6-astra`, `gpt-6-luna`) ahead of legacy GPT-5.6/5.4 models.
- Send `OpenAI-Beta: responses=experimental` in `CodexAdapter.DiscoverModels` when querying `chatgpt.com/backend-api/codex/models`.
- In `GatewayKeysPage.tsx`, prefer live-discovered `c.models` without mixing stale `preset.default_models` when live models exist, and default snippet examples to the first live model (or `codex/gpt-6.2-sol`).

## Out of scope

- Changes to Antigravity (`AGM`) accounts or proxy routing algorithms.

## Affected files

- `internal/provider/registry.go`
- `internal/provider/codex_executor.go`
- `desktop/src/pages/GatewayKeysPage.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] Codex default models updated to GPT-6 generation and `OpenAI-Beta` header added to live model discovery.
- [x] GUI Combo picker displays live models cleanly without stale fallback pollution and synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.79s).
- [x] All Go, TypeScript, and ACKit gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.79s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed.
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 173 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
