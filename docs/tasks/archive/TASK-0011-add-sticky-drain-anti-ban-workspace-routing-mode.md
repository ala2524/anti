---
id: "TASK-0011"
title: "Add sticky_drain anti-ban workspace routing mode"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add sticky_drain anti-ban workspace routing mode.

## Scope

- Implement `sticky_drain` routing mode in `internal/proxy/router.go` with thread-safe in-memory sticky workspace tracking (`stickyPool`) so a Codex OAuth session stays pinned to one active workspace until it hits `min_quota_pct` or 429 cooldown, then seamlessly transitions and locks onto the next highest-quota workspace.
- Expose `GetStickyWorkspace(keyID, connID string)` / `RecordStickyChoice(keyID, connID, wsID string)` so `server.go` updates the sticky lock on successful responses and clears/rotates cleanly on cooldown.
- Add unit tests verifying sticky retention across calls, automatic drain transition when remaining quota drops below `min_quota_pct`, and failover lock shift on 429 cooldown.

## Out of scope

- Named model combos (Phase 3 / `TASK-0012`).
- Desktop UI updates (Phase 4 / `TASK-0013`).

## Affected files

- `internal/proxy/router.go`
- `internal/proxy/server.go`
- `internal/proxy/server_test.go`

## Required tests

- `go vet ./...`
- `go test -count=1 ./internal/proxy/...`

## Acceptance criteria

- [x] `sticky_drain` routing mode implemented with sticky lock persistence and automatic failover shift.
- [x] Unit tests cover sticky retention, threshold drain switch, and 429 cooldown lock transfer (`go test -count=1 ./internal/proxy/...` passed 0.660s).
- [x] All Go tests and ACKit scan pass cleanly (`ackit scan --ci`: 0 active findings, readiness 97/100).

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./internal/proxy/...`.
2. Run `ackit scan --ci`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: passed (exit 0).
- `go test -count=1 ./internal/proxy/...`: passed (0.660s, including `TestStickyDrainRoutingAndThresholdShift`).
- `ackit scan --ci`: 169 files scanned, 0 active, readiness 97/100.
