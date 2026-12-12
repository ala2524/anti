---
id: "TASK-0022"
title: "Detect suspended/blocked Antigravity accounts, sink to bottom, and badge in UI"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Ensure Antigravity-suspended/blocked accounts (including prompt-level suspensions like "hesabın erişimi durduruldu / account has been suspended" where OAuth and `/quota` still return 200) are reliably detected during `refresh`, `validate`, and `warmup`, persisted as `blocked`, sorted to the very bottom of account lists in CLI and GUI, badged clearly, and guarded during `switch`.

## Scope

- [x] Enhance `internal/api/api.go` and `cmd/warmup.go` to detect suspension/block errors during `loadCodeAssist`, `RefreshAccountQuota`, and `warmup` prompts without falsely clearing `blocked` on `/quota` 200 OK.
- [x] Sort `blocked` accounts to the very bottom across CLI (`cmd/accounts.go`) and all GUI sort modes (`desktop/src/components/shared.ts`), and add `anti block` / `anti unblock` CLI commands.
- [x] Update GUI (`AccountsPage.tsx`, `Sidebar.tsx`, `AccountAnalyticsPanel.tsx`, `AccountAlertsBanner.tsx`) with clear `Askıda / Bloke` badges, dimmed rows, `switch` confirmation guard for blocked accounts, and rebuild `cmd/anti-gui/ui/`.
- [x] Add/update unit tests and run `go test ./...`, `go vet ./...`, `npx tsc --noEmit`, `npm run build`, `ackit doctor`, `ackit task doctor`, and `ackit scan --ci`.

## Out of scope

- Making unsolicited extra inference calls during passive `list` or `refresh` that would burn user quota without opt-in.

## Affected files

- `internal/api/api.go`, `internal/api/api_test.go`
- `cmd/warmup.go`, `cmd/warmup_test.go`
- `cmd/accounts.go`, `cmd/accounts_test.go`
- `desktop/src/components/shared.ts`, `desktop/src/pages/AccountsPage.tsx`, `desktop/src/components/Sidebar.tsx`, `desktop/src/components/AccountAnalyticsPanel.tsx`
- `cmd/anti-gui/ui/` (built assets)

## Required tests

- `go test ./...`
- `go vet ./...`
- `npx tsc --noEmit` (in `desktop/`)
- `npm run build` (in `desktop/`)
- `ackit doctor && ackit task doctor && ackit scan --ci`

## Acceptance criteria

- [x] Prompt-level suspension/403 errors in `warmup` mark account `blocked` (not `reauth_required`).
- [x] `loadCodeAssist` ineligible/suspension hints are detected even when `ProjectID`/`CurrentTierID` is present, and `RefreshAccountQuota` preserves `blocked` when `/quota` returns 200.
- [x] `blocked` accounts always sort to the very bottom in CLI and all GUI sort modes.
- [x] GUI displays a clear `Askıda / Bloke` badge next to blocked accounts and warns before switching to a blocked account.
- [x] All Go, TypeScript, and ACKit gates pass.

## Test steps

1. Run `go test ./...` and `go vet ./...`.
2. Run `npx tsc --noEmit` and `npm run build` in `desktop/`, sync to `cmd/anti-gui/ui/`, and verify `go build ./cmd/anti-gui`.
3. Run `ackit doctor`, `ackit task doctor`, and `ackit scan --ci`.

## Risks

- Clearing `blocked` too aggressively on `/quota` 200 would lose prompt-level suspension state; mitigated by preserving `blocked` until `warmup` succeeds or user runs `anti unblock`.

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build` (in `desktop/`): passed (exit 0; 2044 modules transformed, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./... && go build ./...`: passed (all packages OK, `cmd` 3.342s, `internal/api`, `internal/db`, `internal/provider`, `internal/proxy`, `internal/apikey` all passed).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (all doctor checks passed, task set integrity OK, 186 files scanned, 0 active, readiness 97/100).
