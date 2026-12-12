---
id: "TASK-0029"
title: "Distinguish prompt/manual blocked status from transient API 403 and log validate/refresh-all"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Distinguish prompt/manual blocked status from transient API 403 and log validate/refresh-all.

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

- Added `validate` and `refresh-all` to `recordAntigravityActivity` allowlist in `cmd/anti-gui/antigravity_usage_handlers.go`.
- Tagged prompt-level (`[prompt]`) and manual (`[manual]`) blocks in `cmd/warmup.go` and `cmd/accounts.go`, and updated `RefreshAccountQuota` in `internal/api/api.go` so transient API 403 blocks recover automatically when `loadCodeAssist` + `/quota` return healthy 200 OK while `[prompt]`/`[manual]` blocks remain preserved.
- `go vet ./... && go test ./...`: passed (`cmd` 4.256s, `cmd/anti-gui` 0.768s, `internal/api` 0.530s, `internal/provider` 0.208s, `internal/proxy` 0.563s).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (202 files scanned, 0 active, readiness 97/100).
