---
id: "TASK-0033"
title: "Phase 0: ACP model verification, pool concurrency & SQLite pooling"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 0: ACP model verification, pool concurrency & SQLite pooling.

## Scope

- ACP `session/set_config_option` model selection & verification (fail loudly on `-32602`/mismatch, no silent fallback) + live `availableModels` discovery.
- `ACPPool` lock-inversion fix (`ioMu` separated from `metaMu`/atomics), `acpInitTimeout` (`15s`), `sync.Once` close, stderr ring buffer, Windows Job Object + Unix process-group cleanup, 1m TTL reaper, `CloseAll` on account switch.
- Shared SQLite `*sql.DB` pool (`pooledDB`), direct `GetProviderConnection`/`GetComboByIDOrName` queries, atomic `BEGIN IMMEDIATE` `workspaces_json` transactions.
- Fix pinned workspace cooldown bypass in `router.go` and `"sticky_drain"` support in `cmd/gateway.go` + `cmd/anti-gui/gateway_handlers.go`.

## Out of scope

- Phases 1–5 (Ban shield, local HTTP security, protocol translators, UX/CLI, frontend perf).

## Affected files

- `internal/provider/acp_pool.go`, `acp_pool_windows.go`, `acp_pool_other.go`, `antigravity_acp.go`, `registry.go`, `antigravity_acp_test.go`
- `internal/db/db.go`, `gateway_store.go`, `gateway_store_test.go`
- `internal/proxy/router.go`, `server.go`, `server_test.go`
- `cmd/accounts.go`, `cmd/gateway.go`, `cmd/anti-gui/runner.go`, `cmd/anti-gui/gateway_handlers.go`

## Required tests

- `go vet ./...`
- `go test -timeout 30s -count=1 ./...`

## Acceptance criteria

- [x] Implementation matches scope.
- [x] Test plan executed with pass counts recorded.

## Test steps

1. Run `go vet ./...` and `go test -timeout 30s -count=1 ./...` covering all 18 packages including `TestACPConfigOptionModelVerificationAndConcurrency`, `TestConcurrentWorkspaceCooldownAndQuotaTx`, and `TestPinnedWorkspaceCooldownNeverBypassed`.

## Risks

- Reverted quickly via commit if needed.

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: exited 0.
- `go test -timeout 30s -count=1 ./...`: all 18 Go packages passed (`cmd` 7.93s, `cmd/anti-gui` 2.28s, `internal/db` 2.14s, `internal/provider` 0.38s, `internal/proxy` 0.99s, etc.).
