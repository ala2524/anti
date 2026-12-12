---
id: "TASK-0041"
title: "Fix duplicate anti-gui windows on tray click by focusing existing app window"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Fix duplicate anti-gui windows on tray click by focusing existing app window.

## Scope

1. Enumerate and restore/focus an existing minimized or background `anti` app-mode Chromium/Edge window (`Chrome_WidgetWin_1`, title `"anti"`) on Windows before opening a new window (`cmd/anti-gui/browser_windows.go`, `browser_other.go`, `browser.go`).
2. Add a 2.5s launch debounce window (`appWindowLaunchCooldown`) in `openWindowsAppWindow` and remove duplicate `wmLButtonDbl` handling in `cmd/anti-gui/tray_windows.go`.
3. Update tooltip copy in `cmd/anti-gui/tray_icon.go` and add unit tests in `cmd/anti-gui/tray_test.go`.

## Out of scope

- Pushing to remote unless requested.

## Affected files

- `cmd/anti-gui/browser.go`
- `cmd/anti-gui/browser_windows.go`
- `cmd/anti-gui/browser_other.go`
- `cmd/anti-gui/tray_windows.go`
- `cmd/anti-gui/tray_icon.go`
- `cmd/anti-gui/tray_test.go`

## Required tests

- `go vet ./...`
- `go test -timeout 30s -count=1 ./...`
- `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`
- Cross-builds (`linux/amd64`, `darwin/arm64`)
- `ackit doctor && ackit task doctor && ackit scan --ci && ackit readiness`

## Acceptance criteria

- [x] Existing-window focus/restore, 2.5s debounce, and `wmLButtonUp`-only tray click handling implemented.
- [x] Unit tests, cross-platform builds, and ACKit gates pass.

## Test steps

1. Run `go vet ./...` and `go test -timeout 30s -count=1 ./...`.
2. Build `-H=windowsgui`, `linux/amd64`, and `darwin/arm64`.
3. Run `ackit doctor && ackit task doctor && ackit scan --ci && ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- Added Win32 top-level window enumeration (`findExistingWindowsAppWindow`) and restore/foreground focus (`focusExistingWindowsAppWindow`) in `cmd/anti-gui/browser_windows.go` (plus non-Windows stub `browser_other.go`).
- Added `isAntiAppWindow` matching `Chrome_WidgetWin_1` + title `"anti"` and a 2.5s serialized launch debounce (`openWindowsAppWindow` in `cmd/anti-gui/browser.go`) so tray clicks or relaunches focus the open/minimized `anti` window instead of spawning duplicates.
- Updated `cmd/anti-gui/tray_windows.go` to handle `wmLButtonUp` without duplicate `wmLButtonDbl` triggers, updated `formatTrayTooltip` in `cmd/anti-gui/tray_icon.go`, and added unit tests in `cmd/anti-gui/tray_test.go`.
- Verification passed:
  - `go vet ./...` and `go test -timeout 30s -count=1 ./...`: 18/18 packages passed (including `TestIsAntiAppWindow` & `TestOpenWindowsAppWindowFocusAndDebounce`).
  - `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui` + `CGO_ENABLED=0` `linux/amd64` and `darwin/arm64` cross-builds passed.
  - `ackit doctor`, `ackit task doctor`, `ackit scan --ci` (233 files, 0 active findings), `ackit readiness` (`100/100`).
