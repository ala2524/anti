---
id: "TASK-0024"
title: "P2: Add official agy acp provider adapter and stateful ACP session pool"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: P2: Add official agy acp provider adapter and stateful ACP session pool.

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

- Added `internal/provider/acp_pool.go` (isolated empty-dir `agy acp --stdio` session pool, idle TTL eviction, `ListSessions`/`CloseSession`/`CloseAll`).
- Added `internal/provider/antigravity_acp.go` (`antigravity_acp` adapter with stateless->stateful delta forwarding, thinking+text SSE streaming, and 403/429 error classification).
- Registered `antigravity` preset + `antigravity_acp` adapter in `internal/provider/registry.go` and wired `DefaultACPPool().CloseAll()` on proxy shutdown.
- `go test ./internal/provider/...`: passed (`TestAntigravityACPDeltaForwardingAndErrors` + all provider tests OK in 0.149s).
