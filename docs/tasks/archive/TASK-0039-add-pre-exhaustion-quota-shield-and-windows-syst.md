---
id: "TASK-0039"
title: "Add pre-exhaustion quota shield and Windows system tray mode"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Add pre-exhaustion quota shield and Windows system tray mode.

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

1. Run `cd desktop; npx tsc --noEmit; npm run build`, `go mod verify`, `go vet ./...`, `go test -timeout 30s -count=1 ./...`, Windows GUI build, cross-platform builds (`linux/amd64`, `darwin/arm64`), and ACKit gates (`doctor`, `task doctor`, `scan --ci`, `readiness`).

## Risks

- Win32 syscall / struct alignment on `Shell_NotifyIconW`; mitigated using exact `NOTIFYICONDATAW` / `WNDCLASSEXW` layouts tested via `go vet ./...`, `-H=windowsgui` build, and `tray_test.go` unit tests.

## Rollback plan

Focused commit revert.

## Completion notes

- Pre-Exhaustion Quota Shield:
  - `internal/db/gateway_store.go`: Added monotonic `MergeObservedQuota` / `mergeObservedQuotaAt` preserving higher usage counters within active reset windows, retaining missing buckets (e.g. `weekly`), and resetting cleanly once reset timestamps pass; wired into `UpdateWorkspaceQuota` and `UpdateConnectionQuota`.
  - `internal/proxy/router.go`: Added `PreExhaustionFloorPct` (default `5%`, configurable via `ANTI_QUOTA_SHIELD_PCT` or `quota_shield_pct` setting) and `EffectiveMinQuotaPct` for `codex`/`antigravity`, plus expired-reset window auto-recovery in `minRemainingQuotaPctAt`.
  - `cmd/anti-gui/gateway_handlers.go` & `desktop/src/`: Exposed `quota_shield_pct` in `GET /api/gateway/proxy/status` and `POST /api/gateway/proxy/quota-shield` with GUI control in `GatewayKeysPage.tsx`.
- Windows System Tray & Single-Instance Mode:
  - `cmd/anti-gui/tray_icon.go`, `tray_windows.go`, `tray_other.go`, `runner.go`, `main.go`: Implemented embedded `icon.ico` frame extraction, per-data-dir single-instance mutex (`Local\anti-gui-instance-*`) + `gui.instance.json` URL handoff, pure-Go Win32 `Shell_NotifyIconW` system tray icon with right-click menu (`Paneli Aç`, `API Proxy Başlat/Durdur`, `Çıkış`), `--tray` / `--no-tray` flags, proxy-status tooltip updates, and Titlebar `tray_active` hint.
- Verification:
  - `cd desktop; npx tsc --noEmit; npm run build` -> exit 0, synced to `cmd/anti-gui/ui/`.
  - `go mod verify && go vet ./... && go test -timeout 30s -count=1 ./...` -> exit 0, all 18 Go packages passed (including `TestMergeObservedQuotaMonotonicAndWindowReset`, `TestQuotaShieldExpiredResetAutoRecoveryAndPreExhaustionFloor`, `TestExtractICOFrameFormatTooltipAndInstanceFile`, and `quota-shield` handler test).
  - `go build -ldflags "-H=windowsgui" ./cmd/anti-gui`, `linux/amd64`, `darwin/arm64` -> exit 0.
  - ACKit gates: `ackit doctor`, `ackit task doctor`, `ackit scan --ci` (0 active / 227 files), `ackit readiness` **100/100**.
