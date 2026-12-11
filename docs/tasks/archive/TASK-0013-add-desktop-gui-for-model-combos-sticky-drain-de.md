---
id: "TASK-0013"
title: "Add Desktop GUI for model combos, sticky_drain default, and active sticky badge"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add Desktop GUI for model combos, sticky_drain default, and active sticky badge.

## Scope

- Update `GatewayRoutingMode` to include `sticky_drain` and make `sticky_drain` + anti-ban defaults (`RPM: 12`, `Min Kota: %15`) the default in `GatewayKeysPage.tsx`.
- Add 9Router-style **Combo'lar (Model Zincirleri)** management card in `GatewayKeysPage.tsx` (create with ordered `provider/model` steps, toggle enable/disable, copy `combo/<name>`, delete) and auto-reflect active combos in code snippets.
- Show **`Aktif Kilit (Sticky)`** badge on the active locked workspace in `GatewayConnectionsPage.tsx`.
- Rebuild `desktop/dist` and sync to `cmd/anti-gui/ui/`.

## Out of scope

- Changes to Antigravity (`AGM`) tabs or account storage.

## Affected files

- `desktop/src/lib/types.ts`
- `desktop/src/lib/bridge.ts`
- `desktop/src/pages/GatewayKeysPage.tsx`
- `desktop/src/pages/GatewayConnectionsPage.tsx`
- `desktop/src/App.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] Desktop UI updated with `sticky_drain` defaults, Combo CRUD card, and active sticky workspace badge, synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.44s).
- [x] All Go, TypeScript, and ACKit quality gates pass with recorded evidence.

## Test steps

1. Run `cd desktop; npx tsc --noEmit; npm run build` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2043 modules, built in 2.44s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`cmd` 3.756s, `cmd/anti-gui` 0.842s, `internal/db` 0.626s, `internal/proxy` 0.493s, `internal/provider` 0.207s, etc.).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 171 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
