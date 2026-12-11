---
id: "TASK-0008"
title: "Single-OAuth multi-workspace pool and manual Codex OAuth URL copy"
status: completed
schemaVersion: 2
dependencies:
  - "TASK-0007"
createdAt: "2026-12-12"
completedAt: 2026-12-11
---


## Purpose

Avoid repeated Codex OAuth logins/verification codes per workspace (which risk account blocks and rotating refresh token collisions) by enforcing 1 email = 1 OAuth session, discovering all accessible workspaces via JWT + `accounts/check`, allowing individual or "Select All" workspace pooling, isolating per-workspace quotas/cooldowns, and providing manual OAuth URL copy in `BrowserLoginDialog` for Outlook/non-Gmail accounts.

## Scope

- `internal/db/gateway_store.go` & `gateway_store_test.go`: single-email Codex deduplication, per-workspace `Enabled`/`CooldownUntil`/`Quota`, and workspace pool update helpers.
- `internal/provider/codex_workspaces.go` [NEW], `codex_oauth.go`, `provider_test.go`: `accounts/check/v4-2023-04-27` live discovery (all active workspaces enabled by default) and per-workspace `/wham/usage` refresh.
- `internal/proxy/router.go`, `server.go`, `server_test.go`, `cmd/gateway.go`: workspace-level candidate expansion, per-workspace cooldown isolation, CLI `--discover` & `select-workspaces`.
- `cmd/anti-gui/gateway_handlers.go`, `gateway_handlers_test.go`, and `desktop/src/` (`BrowserLoginDialog.tsx`, `GatewayConnectionsPage.tsx`, `GatewayKeysPage.tsx`, `types.ts`, `bridge.ts`, `App.tsx`): multi-workspace checkbox UI, "Tümünü Seç", anti-reauth notice, and 1-click OAuth URL copy for Outlook/manual browsers.
- Rebuild `cmd/anti-gui/ui/` and `dist/anti-v1.1.0-windows-amd64/`.

## Out of scope

- Altering Antigravity (`accounts`) table or Google OAuth flows.

## Affected files

- `internal/db/gateway_store.go`
- `internal/db/gateway_store_test.go`
- `internal/provider/codex_workspaces.go`
- `internal/provider/codex_oauth.go`
- `internal/provider/provider_test.go`
- `internal/proxy/router.go`
- `internal/proxy/server.go`
- `internal/proxy/server_test.go`
- `cmd/gateway.go`
- `cmd/anti-gui/gateway_handlers.go`
- `cmd/anti-gui/gateway_handlers_test.go`
- `desktop/src/lib/types.ts`
- `desktop/src/lib/bridge.ts`
- `desktop/src/components/BrowserLoginDialog.tsx`
- `desktop/src/pages/GatewayConnectionsPage.tsx`
- `desktop/src/pages/GatewayKeysPage.tsx`
- `desktop/src/App.tsx`
- `cmd/anti-gui/ui/**`

## Required tests

- `go vet ./...`
- `go test -count=1 ./...`
- `cd desktop && npx tsc --noEmit && npm run build`
- `ackit doctor && ackit task doctor && ackit scan --ci && ackit readiness`

## Acceptance criteria

- [x] `internal/db` single-email Codex merge & per-workspace state helpers implemented and tested.
- [x] `internal/provider` live workspace discovery & per-workspace quota refresh implemented and tested.
- [x] `internal/proxy` workspace-level expansion & cooldown isolation + CLI `workspaces --discover` / `select-workspaces` implemented and tested.
- [x] `cmd/anti-gui` + `desktop/src` multi-workspace checkboxes, "Tümünü Seç", and manual Codex OAuth URL copy implemented, synced, and verified.
- [x] Full Go, Frontend, ACKit gates, and `dist/anti-v1.1.0-windows-amd64` build pass with recorded evidence.

## Test steps

1. Run `go vet ./...` and `go test -count=1 ./...`.
2. Run `cd desktop; npx tsc --noEmit; npm run build` and sync `cmd/anti-gui/ui/`.
3. Run `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.
4. Run `.\scripts\build-release.ps1 -Version v1.1.0`.

## Risks

- Rotating refresh tokens must remain strictly serialized under a single connection ID per email.

## Rollback plan

Focused commit revert.

## Completion notes

- Enforced 1 email = 1 Codex OAuth session in `internal/db/gateway_store.go` (`UpsertProviderConnection`, `MergeWorkspaces`, `SetWorkspacesEnabled`, `SetWorkspaceCooldown`, `UpdateWorkspaceQuota`).
- Added `internal/provider/codex_workspaces.go` (`DiscoverCodexWorkspaces` via `accounts/check/v4-2023-04-27` + JWT fallback, defaulting newly discovered active workspaces to `Enabled=true`; `RefreshCodexWorkspacesQuotas` with 350ms polite spacing).
- Added workspace-level candidate expansion and isolated per-workspace cooldowns in `internal/proxy/router.go` & `server.go`, plus `anti provider workspaces --discover` and `anti provider select-workspaces --all|--ids` in `cmd/gateway.go`.
- Added `/api/gateway/connections/{id}/workspaces/discover` and `/workspaces/select` in `cmd/anti-gui/gateway_handlers.go`, multi-workspace checkbox UI + "Tümünü Seç" + "Sadece Varsayılan" in `GatewayConnectionsPage.tsx`, and manual `auth.openai.com` OAuth URL generation + 1-click copy in `BrowserLoginDialog.tsx` for Outlook/manual browser logins.
- `go vet ./...`: exit 0.
- `go test -count=1 ./...`: 17/17 packages PASS (including `TestDiscoverCodexWorkspacesAndPerWorkspaceQuotas`, `TestWorkspaceLevelCooldownIsolation`, and `TestGatewayHandlersCRUDAndProxyLifecycle`).
- `cd desktop && npx tsc --noEmit && npm run build`: exit 0 (synced to `cmd/anti-gui/ui/`).
- `ackit doctor`, `ackit task doctor`: PASS (exit 0); `ackit scan --ci`: `166 files scanned, 0 active, 0 suppressed`, readiness `97/100` (exit 0).
