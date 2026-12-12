---
id: "TASK-0030"
title: "Fix default workspace quota sync, workspace cooldown clearing, and Codex burst 429 backoff"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Fix default workspace quota sync, workspace cooldown clearing, and Codex burst 429 backoff.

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

- Updated `UpdateConnectionWorkspace` in `internal/db/gateway_store.go` to sync the selected workspace's cached quota and plan type onto the connection (`CANLI KOTA PENCERELERİ` + left card), and updated `SetConnectionCooldown(..., 0, "")` to clear per-workspace cooldowns as well.
- Updated `handleGatewayConnectionWorkspace` and `handleGatewayConnectionPatch` (`clear_cooldown`) in `cmd/anti-gui/gateway_handlers.go` to call `proxy.ClearStickyChoices()`.
- Updated `parseCodexRetryAfter` in `internal/provider/codex_usage.go` so transient burst 429s when `x-codex-primary-used-percent < 90` cap fallback cooldown at 5 minutes instead of multi-hour `x-codex-primary-reset-after-seconds`.
- Updated `desktop/src/pages/GatewayConnectionsPage.tsx` to display remaining cooldown minutes + reason tooltip on workspace rows and show `Cooldown Temizle` whenever the connection or any workspace is in cooldown.
- `npx tsc --noEmit && npm run build` (`desktop/`): passed (2044 modules, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./...`: passed (`cmd` 3.645s, `cmd/anti-gui` 0.845s, `internal/db` 0.801s, `internal/provider` 0.201s, `internal/proxy` 0.568s).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (203 files scanned, 0 active, readiness 97/100).
