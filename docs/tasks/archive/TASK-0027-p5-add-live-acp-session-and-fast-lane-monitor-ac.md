---
id: "TASK-0027"
title: "P5: Add live ACP session and fast-lane monitor across proxy, GUI, and CLI"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: P5: Add live ACP session and fast-lane monitor across proxy, GUI, and CLI.

## Scope

- 

## Out of scope

- 

## Affected files

- 

## Required tests

- 

## Acceptance criteria

- [x] Implementation matches scope.
- [x] Test plan executed with pass counts recorded.

## Test steps

1. 

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- Added `GET /api/gateway/sessions` and `DELETE /api/gateway/sessions/{id}` in `cmd/anti-gui/gateway_handlers.go` and enriched `/health` in `internal/proxy/server.go` with `acp_sessions` and `fast_lane_hits`.
- Added live Antigravity (`agy acp`) sessions & Flash Fast-Lane monitor card in `desktop/src/pages/GatewayUsagePage.tsx` with `bridge.gateway.getSessions()` / `closeSession(id)`.
- `npx tsc --noEmit && npm run build` (`desktop/`): passed (2044 modules transformed, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./... && go build ./...`: passed across all packages (`cmd`, `cmd/anti-gui`, `internal/provider`, `internal/proxy`, etc.).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (200 files scanned, 0 active, Security 100/100, readiness 97/100).
