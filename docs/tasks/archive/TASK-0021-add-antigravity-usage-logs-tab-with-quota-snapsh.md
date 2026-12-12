---
id: "TASK-0021"
title: "Add Antigravity Usage & Logs tab with quota snapshots, time-series chart, and activity logs"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-12
---


## Purpose

Implement: Add Antigravity Usage & Logs tab with quota snapshots, time-series chart, and activity logs.

## Scope

- Add `account_usage_snapshots` and `account_activity_logs` tables to `internal/db/db.go` plus query/recording helpers in `internal/db/antigravity_usage.go` with unit tests.
- Add `GET /api/antigravity/usage` in `cmd/anti-gui/antigravity_usage_handlers.go` and hook automatic quota snapshot recording (throttled per-email) + CLI action activity logging (`switch`, `refresh`, `warmup`, `login`, `verify-*`) in `cmd/anti-gui/runner.go`.
- Add `"usage"` (`Kullanım & Loglar`) tab to Antigravity `NAV_ITEMS` (`shared.ts`, `Sidebar.tsx`) and create `desktop/src/pages/AntigravityUsagePage.tsx` with 5 KPI cards, hourly/daily Gemini Pro / Claude / Flash chart, per-account quota breakdown table, and activity logs.

## Out of scope

- Scraping external IDE chat histories or raw Google token counters not exposed by the Antigravity quota API.

## Affected files

- `internal/db/db.go`, `internal/db/antigravity_usage.go`, `internal/db/antigravity_usage_test.go`
- `cmd/anti-gui/antigravity_usage_handlers.go`, `cmd/anti-gui/runner.go`
- `desktop/src/components/shared.ts`, `desktop/src/components/Sidebar.tsx`, `desktop/src/lib/types.ts`, `desktop/src/lib/bridge.ts`, `desktop/src/pages/AntigravityUsagePage.tsx`, `desktop/src/App.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] `account_usage_snapshots` and `account_activity_logs` tables, CRUD/aggregation helpers, and unit tests implemented (`internal/db` passed 0.836s).
- [x] `GET /api/antigravity/usage` endpoint and automatic snapshot/activity recording wired in `cmd/anti-gui/` (`cmd/anti-gui` passed 0.952s).
- [x] `AntigravityUsagePage.tsx` and Sidebar `Kullanım & Loglar` tab implemented and synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.68s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.68s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`internal/db` 0.836s including `TestAntigravityUsageSnapshotsAndActivityLogs`, `cmd/anti-gui` 0.952s).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 185 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
