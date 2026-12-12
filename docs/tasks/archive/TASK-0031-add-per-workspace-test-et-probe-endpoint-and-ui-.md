---
id: "TASK-0031"
title: "Add per-workspace Test Et probe endpoint and UI button in GatewayConnectionsPage"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Add per-workspace Test Et probe endpoint and UI button in GatewayConnectionsPage.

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

- Added `POST /api/gateway/connections/{id}/workspaces/{wsId}/test` in `cmd/anti-gui/gateway_handlers.go` to send a lightweight per-workspace probe, clear cooldown on success (or apply bounded burst cooldown on failure), and sync observed quota.
- Added `bridge.gateway.testWorkspace` in `desktop/src/lib/bridge.ts`, wired `handleTestGatewayWorkspace` in `desktop/src/App.tsx`, and added a `Test Et` button + inline result badge on every workspace row in `desktop/src/pages/GatewayConnectionsPage.tsx`.
- `npx tsc --noEmit && npm run build` (`desktop/`): passed (2044 modules, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./...`: passed (`cmd` 5.188s, `cmd/anti-gui` 0.741s, `internal/provider` 0.179s, all packages OK).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (204 files scanned, 0 active, readiness 97/100).
