---
id: "TASK-0010"
title: "Add passive Codex quota header parsing, Retry-After cooldown, jitter/TTL cache, and concurrency guard"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add passive Codex quota header parsing, Retry-After cooldown, jitter/TTL cache, and concurrency guard.

## Scope

- Parse Codex rate-limit response headers (`x-codex-primary-used-percent`, `x-codex-secondary-used-percent`, `x-codex-*-reset-after-seconds`) passively during inference to update workspace quota without extra `/wham/usage` polling.
- Parse Codex `Retry-After` / `x-codex-primary-reset-after-seconds` on 429 responses for accurate cooldown duration.
- Add 2-minute TTL cache, hidden/cooldown skip, and 700ms–1400ms jitter spacing to `RefreshCodexWorkspacesQuotas`.
- Add per-connection in-flight concurrency limiter (default max 2 concurrent requests for Codex) in `internal/proxy/server.go`.

## Out of scope

- Sticky-drain workspace routing (Phase 2 / `TASK-0011`).
- Combo model chains (Phase 3 / `TASK-0012`).

## Affected files

- `internal/provider/provider.go`
- `internal/provider/codex_usage.go`
- `internal/provider/codex_executor.go`
- `internal/provider/codex_workspaces.go`
- `internal/provider/provider_test.go`
- `internal/proxy/server.go`
- `internal/proxy/server_test.go`

## Required tests

- `go vet ./...`
- `go test -count=1 ./internal/provider/... ./internal/proxy/...`

## Acceptance criteria

- [x] Passive Codex rate-limit header parsing, `Retry-After` reset parsing, and jitter/TTL quota cache implemented and unit-tested (`go test -count=1 ./internal/provider/...` passed 0.241s).
- [x] Proxy persists passive `ObservedQuota` and enforces per-connection Codex concurrency semaphore (max 2 in-flight), unit-tested (`go test -count=1 ./internal/proxy/...` passed 0.441s).
- [x] All Go tests and ACKit quality gates pass with recorded evidence.

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./...`.
2. Run `ackit scan --ci` and `ackit doctor`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: passed (exit 0).
- `go test -count=1 ./internal/provider/... ./internal/proxy/...`: passed (`internal/provider` 0.241s, `internal/proxy` 0.441s).
- `ackit scan --ci` and `ackit doctor`: verified clean before archiving.
