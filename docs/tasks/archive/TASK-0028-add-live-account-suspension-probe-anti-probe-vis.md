---
id: "TASK-0028"
title: "Add live account suspension probe (anti probe), visible panel controls, and sidebar switch guard"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Add live account suspension probe (anti probe), visible panel controls, and sidebar switch guard.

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

- Added `anti probe <email|alias>` in `cmd/warmup.go` and allowed `"probe"` in `cmd/anti-gui/antigravity_usage_handlers.go` to send a single lightweight `agy` prompt (restoring original CLI creds) and persist `blocked`/`validation_required`/`cooldown`/`reauth_required`.
- Added visible `Askı Testi` and `Askıda İşaretle` / `Bloku Kaldır` controls + inline red `Hesap Askıda / Erişim Durduruldu` alert strip in `desktop/src/components/AccountAnalyticsPanel.tsx` and `desktop/src/pages/AccountsPage.tsx`.
- Added `blocked` confirmation guard in sidebar quick-switch (`desktop/src/App.tsx`).
- `npx tsc --noEmit && npm run build` (`desktop/`): passed (2044 modules, synced to `cmd/anti-gui/ui/`).
- `go vet ./... && go test ./...`: passed (`cmd` 3.519s incl. `TestProbeAccountMarksBlocked`, `cmd/anti-gui` 0.836s, `internal/api` 0.533s, `internal/proxy` 0.567s).
- `ackit doctor && ackit task doctor && ackit scan --ci`: passed (201 files scanned, 0 active, readiness 97/100).
