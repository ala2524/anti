---
id: "TASK-0017"
title: "Sync official GPT-6/DeepSeek/Claude pricing, bump Codex CLI to 0.177.1, and fix stale DB model fallback"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Sync official GPT-6/DeepSeek/Claude pricing, bump Codex CLI to 0.177.1, and fix stale DB model fallback.

## Scope

- Bump `codexCLIVersion` to `0.177.1` in `internal/provider/codex_executor.go`.
- Fix `CodexAdapter.DiscoverModels`: prefer a non-`org-` ChatGPT UUID workspace for `ChatGPT-Account-ID`, and when live `/backend-api/codex/models` returns empty, prioritize updated `preset.DefaultModels` ahead of stale DB-cached `conn.Models` so users never stay stuck on old `gpt-5.6-*` snapshots.
- Update `internal/provider/registry.go` (`gpt-6.3-astra`, `gpt-6.2-astra`, `gpt-6.2-sol`, `gpt-6.1-terra`, `gpt-6-luna`, etc.) and `internal/provider/pricing.go` with official OpenAI, DeepSeek, and Anthropic per-1M token input/output/cached pricing.
- Expose per-model pricing in `/api/gateway/presets` or inline in `GatewayKeysPage.tsx` Combo picker chips and update placeholders from `gpt-5.6-*` to `gpt-6.2-*`.

## Out of scope

- Changes to Antigravity (`AGM`) accounts or proxy auth.

## Affected files

- `internal/provider/codex_executor.go`, `internal/provider/registry.go`, `internal/provider/pricing.go`, `internal/provider/provider_test.go`
- `cmd/anti-gui/gateway_handlers.go`
- `desktop/src/lib/types.ts`, `desktop/src/lib/bridge.ts`, `desktop/src/pages/GatewayKeysPage.tsx`, `desktop/src/App.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] Official GPT-6 / DeepSeek / Claude pricing, Codex CLI `0.177.1`, and stale-model fallback fix implemented and unit-tested (`internal/provider` passed 0.524s).
- [x] GUI Combo picker displays updated GPT-6 models and per-1M pricing badges cleanly, synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.59s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.59s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed.
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 176 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
