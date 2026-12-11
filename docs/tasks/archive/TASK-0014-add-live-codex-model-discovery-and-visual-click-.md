---
id: "TASK-0014"
title: "Add live Codex model discovery and visual click-to-add Combo step builder"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add live Codex model discovery and visual click-to-add Combo step builder.

## Scope

- Implement live Codex model discovery in `CodexAdapter.DiscoverModels` via `GET https://chatgpt.com/backend-api/codex/models?client_version=...` (with automatic fallback to stored/preset models), and persist discovered Codex models during `handleGatewayConnectionRefresh`.
- Replace manual comma-separated combo step input in `GatewayKeysPage.tsx` with a visual, click-to-add Combo Step Builder:
  - Provider filter tabs, search box, clickable model chips from live discovered + preset models, and a one-click "Canlı Modelleri Çek" refresh action.
  - Ordered chain list with move-up, move-down, remove, plus optional custom model input and click-to-edit existing combos.

## Out of scope

- Changes to Antigravity (`AGM`) account management or proxy protocol.

## Affected files

- `internal/provider/codex_executor.go`, `internal/provider/provider_test.go`
- `cmd/anti-gui/gateway_handlers.go`
- `desktop/src/pages/GatewayKeysPage.tsx`, `desktop/src/App.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `go vet ./...`
- `go test -count=1 ./...`
- `cd desktop; npx tsc --noEmit; npm run build`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] Live Codex `/backend-api/codex/models` discovery implemented, synced on refresh, and unit-tested (`internal/provider` passed 0.160s).
- [x] Visual click-to-add Combo Step Builder implemented in `GatewayKeysPage.tsx` and synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.91s).
- [x] All Go, TypeScript, and ACKit quality gates pass with recorded evidence.

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./...`.
2. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
3. Run `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2043 modules, built in 2.91s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`cmd` 3.644s, `cmd/anti-gui` 0.862s, `internal/provider` 0.261s including `TestCodexLiveDiscoverModels`, `internal/proxy` 0.500s).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 172 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
