---
id: "TASK-0009"
title: "Add connection label edit and workspace rename, hide, and delete controls"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add connection label edit and workspace rename, hide, and delete controls.

## Scope

- Allow editing connection display labels (`label`) inline in the GUI so users can replace raw emails with custom names (while keeping email visible as a subtitle).
- Add workspace custom rename (`name` + `custom_name`), hide/unhide (`hidden` + auto-disable when hidden), and delete controls in DB, proxy router, HTTP API, and desktop GUI.
- Add clear auto-save selection feedback (`X/Y seçili · Otomatik kaydedilir`) and a collapsible hidden-workspaces section (`Gizlenenler (N)`).

## Out of scope

- Deleting the parent connection when a single workspace is deleted (deleting the last workspace simply clears `workspaces`).
- Changes to Antigravity (`AGM`) account management or tabs.

## Affected files

- `internal/db/gateway_store.go`, `internal/db/gateway_store_test.go`
- `internal/proxy/router.go`
- `cmd/anti-gui/gateway_handlers.go`, `cmd/anti-gui/gateway_handlers_test.go`
- `desktop/src/lib/types.ts`, `desktop/src/lib/bridge.ts`, `desktop/src/components/GatewaySidebar.tsx`, `desktop/src/pages/GatewayConnectionsPage.tsx`, `desktop/src/App.tsx`
- `cmd/anti-gui/ui/*` (rebuilt static bundle)

## Required tests

- `go vet ./...`
- `go test -count=1 ./...`
- `cd desktop; npx tsc --noEmit; npm run build`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] DB workspace rename (`CustomName`), hide/unhide (`Hidden`), and delete (`DeleteWorkspace`) implemented and unit-tested (`go test -count=1 ./internal/db/...` passed 0.480s).
- [x] Proxy router skips hidden workspaces unless explicitly pinned (`go test -count=1 ./internal/proxy/...` passed 0.159s).
- [x] GUI HTTP endpoints (`PATCH`/`DELETE /api/gateway/connections/{id}/workspaces/{wsId}`) implemented and tested (`go test -count=1 ./cmd/anti-gui/...` passed 0.689s).
- [x] Desktop UI supports connection label rename, workspace rename, hide/unhide toggle, delete, and auto-save counter, synced to `cmd/anti-gui/ui/` (`tsc --noEmit` + `vite build` passed in 2.80s).
- [x] All Go, TypeScript, and ACKit quality gates pass with recorded command evidence.

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./...`.
2. Run `cd desktop; npx tsc --noEmit; npm run build` and sync `desktop/dist` to `cmd/anti-gui/ui`.
3. Run `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2043 modules, built in 2.80s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...`: passed (exit code 0).
- `go test -count=1 ./...`: all test packages passed (`cmd` 4.179s, `cmd/anti-gui` 0.909s, `internal/db` 0.843s, `internal/proxy` 0.201s, `internal/provider` 0.193s, `internal/apikey` 0.153s, plus all remaining `internal/*` packages).
- `ackit doctor` & `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 167 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
