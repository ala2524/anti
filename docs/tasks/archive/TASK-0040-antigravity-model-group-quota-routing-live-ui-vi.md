---
id: "TASK-0040"
title: "Antigravity model-group quota routing, live UI visibility, and opt-in auto-switch"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Antigravity model-group quota routing, live UI visibility, and opt-in auto-switch.

## Scope

1. Model-group-aware quota routing for Antigravity (`Gemini Models` vs `Claude & GPT Models`) in `internal/proxy/router.go`.
2. Opt-in ban-safe Antigravity automatic account switching on pre-exhaustion / 429 (`internal/proxy/antigravity_switch.go` + `internal/proxy/server.go`), off by default, capped at 3 switches per hour.
3. Backend DTO enrichment (active CLI account email, tier, quota fallback) and `/api/gateway/proxy/antigravity-autoswitch` API endpoint (`cmd/anti-gui/gateway_handlers.go`, `cmd/anti-gui/runner.go`).
4. Frontend visibility & controls: grouped quota windows in `GatewayConnectionsPage.tsx`, live ACP session active-model polling, Antigravity active CLI account & opt-in auto-switch toggle, plus bottleneck fix in `GatewaySidebar.tsx`.
5. Unit tests, full build/sync, ACKit quality gates, and `v1.2.0` release bundle build.

## Out of scope

- Pushing to GitHub remote unless explicitly requested by user.

## Affected files

- `internal/proxy/router.go`
- `internal/proxy/antigravity_switch.go`
- `internal/proxy/antigravity_switch_test.go`
- `internal/proxy/server.go`
- `cmd/anti-gui/gateway_handlers.go`
- `cmd/anti-gui/gateway_handlers_test.go`
- `cmd/anti-gui/runner.go`
- `desktop/src/lib/types.ts`
- `desktop/src/lib/bridge.ts`
- `desktop/src/components/GatewaySidebar.tsx`
- `desktop/src/pages/GatewayConnectionsPage.tsx`
- `desktop/src/App.tsx`
- `cmd/anti-gui/ui/`

## Required tests

- `go mod verify`
- `go vet ./...`
- `go test -timeout 30s -count=1 ./...`
- `cd desktop; npx tsc --noEmit; npm run build`
- `ackit doctor && ackit task doctor && ackit scan --ci && ackit readiness`

## Acceptance criteria

- [x] Model-group-aware quota routing for `antigravity` implemented in `internal/proxy/router.go`.
- [x] Opt-in safe Antigravity auto-account switching (`internal/proxy/antigravity_switch.go`, `server.go`) implemented with 3/hr cap.
- [x] Backend DTO enrichment + `/api/gateway/proxy/antigravity-autoswitch` + frontend UI updates synced to `cmd/anti-gui/ui/`.
- [x] All unit tests, Go/cross-platform builds, ACKit gates (`100/100`), and `v1.2.0` portable release build pass.

## Test steps

1. Run Go unit tests (`internal/proxy`, `cmd/anti-gui`, full `./...`).
2. Run TypeScript typecheck & Vite build, sync assets to `cmd/anti-gui/ui/`.
3. Verify Windows GUI build + Linux/macOS cross-builds + ACKit gates + `anti.exe version` == `v1.2.0`.

- 

## Rollback plan

Focused commit revert.

## Completion notes

- Implemented model-group-aware quota routing (`quotaGroupMatchesModel`, `minRemainingQuotaPctForModel`) in `internal/proxy/router.go` so Gemini exhaustion never blocks Claude & GPT models (and vice versa).
- Implemented opt-in safe Antigravity automatic account switch (`internal/proxy/antigravity_switch.go` + pre-exhaustion & reactive 429 hooks in `internal/proxy/server.go`) with 3-switches/hour sliding limit, `credstore.lock`, ACP pool teardown, and audit logging.
- Enriched `toConnectionDTO` in `cmd/anti-gui/gateway_handlers.go` with active `agy` CLI email/tier/quota fallback and added `POST /api/gateway/proxy/antigravity-autoswitch` + `antigravity_auto_switch` status flag.
- Updated `desktop/src/components/GatewaySidebar.tsx` (bottleneck minimum across groups), `desktop/src/pages/GatewayConnectionsPage.tsx` (grouped quota windows, live active CLI account card, 5s ACP session/model polling, opt-in auto-switch toggle), `types.ts`, `bridge.ts`, and `App.tsx`, synced to `cmd/anti-gui/ui/`.
- Verification passed:
  - `cd desktop; npx tsc --noEmit; npm run build`: exit 0 (`vite v5.4.21` built in 2.54s).
  - `go mod verify`, `go vet ./...`, `go test -timeout 30s -count=1 ./...`: 18/18 packages passed.
  - `go build -ldflags "-H=windowsgui" -o anti-gui.exe ./cmd/anti-gui`: exit 0.
  - Cross-builds (`CGO_ENABLED=0`) `linux/amd64` and `darwin/arm64`: exit 0.
  - `ackit doctor`, `ackit task doctor`, `ackit scan --ci` (230 files, 0 active findings), `ackit readiness` (`100/100`).
