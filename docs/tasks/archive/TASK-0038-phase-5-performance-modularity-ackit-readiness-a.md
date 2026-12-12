---
id: "TASK-0038"
title: "Phase 5: Performance, modularity, ACKit readiness and v1.1.0 release"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 5: Performance, modularity, ACKit readiness and v1.1.0 release.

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

1. Run frontend `npx tsc --noEmit && npm run build`, sync to `cmd/anti-gui/ui/`, run `go mod verify`, `go vet ./...`, `go test -timeout 30s -count=1 ./...`, cross-platform builds (`linux/amd64`, `darwin/arm64`), and ACKit quality gates (`doctor`, `task doctor`, `scan --ci`, `readiness`).

## Risks

- Chunk-splitting or lazy page loading affecting first render; mitigated via `React.Suspense` fallback, top-level `ErrorBoundary`, and full Vite production build verification.

## Rollback plan

Focused commit revert.

## Completion notes

- Process scan (`internal/process/process_windows.go`): Added `isCandidateIDEExeName` pre-filter on `entry.ExeFile` before invoking `OpenProcess` / `QueryFullProcessImageName` / `NtQueryInformationProcess`.
- Frontend performance & resilience (`desktop/`):
  - Created `desktop/src/components/ErrorBoundary.tsx` and wrapped `<App />` in `desktop/src/main.tsx`.
  - Added `manualChunks` (`vendor-react`, `vendor-radix`, `vendor-motion`, `vendor-icons`) in `desktop/vite.config.ts` and converted non-default pages in `App.tsx` to `React.lazy` + `React.Suspense`.
  - Updated `loadGatewayAll` to use `Promise.allSettled` with partial-failure warning toast and added targeted `refreshGatewayKeys`/`refreshGatewayCombos` refreshers.
  - Lazy-loaded `/api/commands` only on `commands` tab or command palette open; slowed `app-status` polling to `8000ms` (`20000ms` in gateway mode).
  - Inlined favicon SVG into `desktop/index.html`, removed `desktop/public/favicon.svg`, cleaned `ACKIT003` false positive in `cmd/launch_test.go`, rebuilt frontend and synced `desktop/dist/*` -> `cmd/anti-gui/ui/`.
- Verification:
  - `cd desktop; npx tsc --noEmit; npm run build`: exit 0 (`index-BRj2HKt2.js` 258.12 kB, split lazy chunks).
  - `go mod verify && go vet ./... && go test -timeout 30s -count=1 ./...`: exit 0, all 18 Go packages passed.
  - Cross-platform `CGO_ENABLED=0 go build ./...`: `linux/amd64` and `darwin/arm64` exited 0.
  - ACKit gates: `ackit doctor` pass, `ackit task doctor` OK, `ackit scan --ci` 0 active/0 suppressed (222 files), `ackit readiness` 100/100 across all 6 dimensions.
