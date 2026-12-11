---
id: "TASK-0012"
title: "Add 9Router-style named model combos across DB, proxy, CLI, and GUI API"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add 9Router-style named model combos across DB, proxy, CLI, and GUI API.

## Scope

- Add `proxy_combos` SQLite table and CRUD helpers (`ComboStep`, `ComboRecord`, `UpsertCombo`, `ListCombos`, `GetComboByIDOrName`, `DeleteCombo`) in `internal/db/`.
- Support `combo/<name>` (and direct `<name>` match) in `internal/proxy/server.go`: expose enabled combos in `/v1/models`, resolve combo steps sequentially so each step drains its eligible provider/workspace pool (respecting `sticky_drain` and cooldowns) before seamlessly failing over to the next step (e.g. secondary model or OpenRouter/DeepSeek fallback).
- Add CLI commands `anti combo list|create|remove` in `cmd/gateway.go`.
- Add GUI HTTP API endpoints `GET/POST /api/gateway/combos`, `PATCH/DELETE /api/gateway/combos/{id}` (plus expose `sticky_workspaces` on `GET /api/gateway/connections`) in `cmd/anti-gui/gateway_handlers.go`.

## Out of scope

- Desktop React UI components for combos (Phase 4 / `TASK-0013`).

## Affected files

- `internal/db/db.go`, `internal/db/gateway_store.go`, `internal/db/gateway_store_test.go`
- `internal/proxy/server.go`, `internal/proxy/server_test.go`
- `cmd/gateway.go`
- `cmd/anti-gui/gateway_handlers.go`, `cmd/anti-gui/gateway_handlers_test.go`

## Required tests

- `go vet ./...`
- `go test -count=1 ./internal/db/... ./internal/proxy/... ./cmd/...`

## Acceptance criteria

- [x] `proxy_combos` table, CRUD helpers, and unit tests implemented (`internal/db` passed 1.454s).
- [x] Proxy exposes `combo/<name>` in `/v1/models` and executes multi-step combo failover across workspaces/providers, unit-tested (`internal/proxy` passed 1.186s).
- [x] CLI `anti combo` and GUI `/api/gateway/combos` endpoints implemented and tested (`cmd` passed 9.718s, `cmd/anti-gui` passed 0.977s).
- [x] All Go tests and ACKit scan pass cleanly (`ackit scan --ci`: 0 active findings, readiness 97/100).

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./...`.
2. Run `ackit scan --ci`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: passed (exit 0).
- `go test -count=1 ./internal/db/... ./internal/proxy/... ./cmd/...`: all passed (`internal/db` 1.454s, `internal/proxy` 1.186s, `cmd` 9.718s, `cmd/anti-gui` 0.977s).
- `ackit scan --ci`: 170 files scanned, 0 active, readiness 97/100.
