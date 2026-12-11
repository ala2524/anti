---
id: "TASK-0006"
title: "Add anti-gui top-level API Gateway tab and modular UI"
status: completed
schemaVersion: 2
dependencies:
  - "TASK-0005"
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Add a top-level `API Gateway` workspace tab in `anti-gui`'s titlebar and build the modular multi-provider & Codex OAuth/Workspace/API Key/Usage UI aligned with `anti`'s Fluent Glass design system.

## Scope

- Backend (`cmd/anti-gui/runner.go`, `cmd/anti-gui/gateway_handlers.go`, `cmd/anti-gui/gateway_handlers_test.go`): embed `*proxy.Manager`, honor optional `gateway_autostart` SQLite setting, shut down cleanly on exit, expose `/api/gateway/*` endpoints and Codex OAuth SSE job.
- Frontend (`desktop/src/`): update `Titlebar.tsx`, `App.tsx`, `BrowserLoginDialog.tsx`, `CommandPalette.tsx`, `shared.ts`, `lib/types.ts`, `lib/bridge.ts`; add `GatewaySidebar.tsx`, `GatewayConnectionsPage.tsx`, `GatewayKeysPage.tsx`, `GatewayUsagePage.tsx`; rebuild & sync to `cmd/anti-gui/ui/`.

## Out of scope

- Altering existing Antigravity (`Antigravity` tab) workflows or layout.

## Affected files

- `cmd/anti-gui/runner.go`
- `cmd/anti-gui/gateway_handlers.go`
- `cmd/anti-gui/gateway_handlers_test.go`
- `desktop/src/**`
- `cmd/anti-gui/ui/**`

## Required tests

- `go vet ./...`
- `go test -count=1 ./cmd/anti-gui/...`
- `cd desktop && npx tsc --noEmit && npm run build`
- `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`
- `ackit scan --ci`

## Acceptance criteria

- [x] `cmd/anti-gui` gateway HTTP handlers, proxy lifecycle integration, and Go handler tests implemented and passing.
- [x] `desktop/src` top-level `API Gateway` tab and modular UI built cleanly (`tsc --noEmit` + `vite build`) and synced to `cmd/anti-gui/ui/`.
- [x] `go vet ./...`, `go test -count=1 ./cmd/anti-gui/...`, `anti-gui.exe` build, and `ackit scan --ci` pass with recorded evidence.

## Test steps

1. Run `go test -count=1 -v ./cmd/anti-gui/...`.
2. Run `cd desktop; npx tsc --noEmit; npm run build` and sync `cmd/anti-gui/ui/`.
3. Run `go vet ./...`, `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`, and `ackit scan --ci`.

## Risks

- Leaving stale hashed assets in `cmd/anti-gui/ui/assets/` bloats the binary; clear `assets/` before copying `desktop/dist/`.
- Direct SQLite calls in `cmd/anti-gui` must synchronize `paths.SetDataDirOverride` / `paths.SetPortableOverride` so portable isolation is never violated.

## Rollback plan

Focused commit revert.

## Completion notes

- Added `cmd/anti-gui/gateway_handlers.go` & `gateway_handlers_test.go` and wired `*proxy.Manager` + `gateway_autostart` + clean shutdown into `cmd/anti-gui/runner.go`.
- Added top-level `Antigravity` | `API Gateway` switcher and `GW :20128` pill in `desktop/src/components/Titlebar.tsx`; wired `BrowserLoginDialog` (`codex_login`), `CommandPalette`, `shared.ts` risk badges, `GatewaySidebar.tsx`, `GatewayConnectionsPage.tsx`, `GatewayKeysPage.tsx`, `GatewayUsagePage.tsx`, `types.ts`, `bridge.ts`, and `App.tsx`.
- Built & synced UI: `npx tsc --noEmit` + `vite build` exit 0 (`dist/assets/index-CZbko-Mx.js`, `dist/assets/index-Bhc-8BZu.css`) synced to `cmd/anti-gui/ui/`.
- `go vet ./...`: exit 0.
- `go test -count=1 ./cmd/anti-gui/...`: 19 tests PASS (0.598s).
- `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`: exit 0.
- `ackit readiness`: `97/100` (exit 0); `ackit scan --ci`: `163 files scanned, 0 active, 0 suppressed` (exit 0); `ackit doctor`: PASS (exit 0).
