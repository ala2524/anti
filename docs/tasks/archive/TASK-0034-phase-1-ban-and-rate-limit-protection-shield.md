---
id: "TASK-0034"
title: "Phase 1: Ban and rate-limit protection shield"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 1: Ban and rate-limit protection shield.

## Scope

- Cross-process file locks (`credstore.lock`, `codex-refresh-<id>.lock`) guarding `switch`, `warmup`, `probe`, `SyncActiveCLIUsage`, and Codex rotating OAuth refresh.
- SingleFlight coalescing (`internal/api/singleflight.go`) on `RefreshAccountQuota` and `GET /api/accounts?live=1`.
- Rate-limit, cooldown, and sticky `[prompt]`/`[manual]` block safety across `validate`, `refresh-all`, `warmup`, `probe`, `verify-account`, `fetchLiveQuotaAndDiag`, `ValidateAccount`, `CheckAccountEligibilityWithURL`.
- Bounded proxy failover (max 3 retries, skip 400/422 & revoked `cand.ID`), 3-state circuit breaker (`internal/proxy/circuit_breaker.go`), ACP pre-first-token streaming error propagation, Codex workspace 429/401 short-circuits & 429 quota header persistence, fail-closed + atomic daily request reservations in `apikey`.

## Out of scope

- Phases 2–5 (local HTTP security, protocol translators, UX/CLI, frontend perf).

## Affected files

- `internal/paths/filelock_windows.go`, `filelock_unix.go`
- `internal/api/singleflight.go`, `usage.go`, `api.go`
- `internal/provider/codex_refresh.go`, `codex_workspaces.go`, `codex_executor.go`, `antigravity_acp.go`
- `internal/proxy/circuit_breaker.go`, `circuit_breaker_test.go`, `server.go`
- `internal/apikey/apikey.go`, `apikey_test.go`
- `cmd/accounts.go`, `cmd/verify_account.go`, `cmd/warmup.go`, `cmd/anti-gui/runner.go`

## Required tests

- `go vet ./...`
- `go test -timeout 30s -count=1 ./...`

## Acceptance criteria

- [x] Implementation matches scope.
- [x] Test plan executed with pass counts recorded.

## Test steps

1. Run `go vet ./...` and `go test -timeout 30s -count=1 ./...` verifying all 18 packages including `TestCircuitBreakerTransitionsAndCooldownGuard` and `TestAtomicInFlightDailyReservation`.

## Risks

- Reverted quickly via commit if needed.

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: exited 0.
- `go test -timeout 30s -count=1 ./...`: all 18 Go packages passed (`cmd` 3.79s, `cmd/anti-gui` 0.92s, `internal/api` 0.71s, `internal/apikey` 0.17s, `internal/db` 1.04s, `internal/provider` 0.20s, `internal/proxy` 0.53s, etc.).
