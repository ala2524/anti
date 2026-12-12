---
id: "TASK-0037"
title: "Phase 4: GUI/CLI UX, live observability and ergonomics"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 4: GUI/CLI UX, live observability and ergonomics.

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

1. Run `go vet ./...`, `go test -timeout 30s -count=1 ./...`, and `cd desktop; npx tsc --noEmit`.

## Risks

- UI state synchronization edge cases across edit/delete/migration flows; mitigated with unit tests for combo testing, portable migration, proxy-running shutdown guard, and TypeScript strict check.

## Rollback plan

Focused commit revert.

## Completion notes

- Batch 4A (Go backend & CLI):
  - `internal/db/gateway_store.go`: Added `ListRecentProxyUsageLogsSince(limit, keyID, sinceUnix)` and delegated `ListRecentProxyUsageLogs` to it.
  - `cmd/anti-gui/gateway_handlers.go`: Added `POST /api/gateway/combos/{id}/test` live combo tester and passed `since` filter in `handleGatewayUsage`.
  - `cmd/anti-gui/runner.go`: Added `POST /api/portable/migrate` (SQLite snapshot + atomic `.mk`/`aliases.json` copy with owner-only ACL & overwrite conflict guard) and skipped auto-shutdown when `proxyMgr.Status().Running` is true.
  - `cmd/launch.go` & `cmd/gateway.go` & `cmd/anti-gui/help_parser.go`: Added Windows case-insensitive env dedup, single `ANTHROPIC_AUTH_TOKEN`, `--auto-start` + `/health` probe + fail-fast key guard in `launch`, `--host`/`--port` on `proxy status`, `RefreshCodexWorkspacesQuotas` in `provider refresh`, `:role` step parsing in `combo create`, routing header output in `proxy test`, and `API Gateway & CLI` help category.
- Batch 4B (React GUI & Observability):
  - `desktop/src/lib/bridge.ts`, `components/GatewaySidebar.tsx`, `pages/GatewayConnectionsPage.tsx`: 1-click `"Antigravity (agy acp) Bağla"`, adaptive modal fields, preset label reset.
  - `desktop/src/pages/GatewayKeysPage.tsx` & `App.tsx`: Combo Edit + `"Test Et"`, Key Edit (with `allowed_connections`), snippet Copy button, `ConfirmDialog` for deleting workspaces & combos, `Titlebar` proxy close confirmation, `LiveTerminal` drawer in Gateway mode.
  - `desktop/src/pages/GatewayUsagePage.tsx`, `PortablePage.tsx`, `AccountAnalyticsPanel.tsx`, `components/shared.ts`: 5s live ACP session polling, `error_code` badge, elapsed/idle session durations, date+time formatting for older logs, portable `data/` migration UI + full Accounts/Gateway reload, duplicate blocked banner removed, warmup copy & `Alt+1..5` shortcuts fixed.
- Verification (`go vet ./... && go test -timeout 30s -count=1 ./... && cd desktop && npx tsc --noEmit`): exit 0, all 18 Go packages passed (`TestMergeLaunchEnvAndMissingKeyGuard`, `TestComboCreateRoleSuffixParsing`, `TestGatewayComboTestAndPortableMigrate`, `TestAutoShutdownSkippedWhileProxyRunning`), `tsc --noEmit` exit 0.
