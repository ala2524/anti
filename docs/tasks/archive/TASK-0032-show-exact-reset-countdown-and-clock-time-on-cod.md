---
id: "TASK-0032"
title: "Show exact reset countdown and clock time on Codex workspace quota badges"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Show exact reset countdown and clock time on Codex workspace quota badges.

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

- Updated `desktop/src/pages/GatewayConnectionsPage.tsx` to render exact 5h/weekly reset timestamps and relative countdowns inline on every workspace row (`5s %92 · 3s 25dk`, `5s dolum: ...`, `Hf: ...`) and exact unlock clock time on workspace `Cooldown` badges.
- `npx tsc --noEmit && npm run build` (`desktop/`): passed (2044 modules, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./...`: passed across all packages (`cmd` 4.037s, `cmd/anti-gui` 0.760s, `internal/api` 0.546s, `internal/db` 0.652s, `internal/provider` 0.186s, `internal/proxy` 0.582s).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (205 files scanned, 0 active, readiness 97/100).
