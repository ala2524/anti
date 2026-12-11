---
id: "TASK-0018"
title: "Add smart_orchestrate complexity and quota-aware Combo orchestration strategy"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add smart_orchestrate complexity and quota-aware Combo orchestration strategy.

## Scope

- Implement zero-latency local request complexity scoring (`ScoreRequestComplexity`) and quota-aware model tier selection (`OrderComboStepsForSmartOrchestration`) in `internal/proxy/orchestrator.go`.
- Support `smart_orchestrate` strategy in `internal/proxy/server.go` so a single Combo (`combo/coding-pro`) automatically routes simple tasks to light/cheap models (e.g. `gpt-6-luna`), standard coding to balanced models (`gpt-6.2-sol`), and heavy architecture/debug tasks to flagship models (`gpt-6.3-astra`), automatically downshifting when workspace quota drops below 40%/25%, while keeping cross-provider steps as failover.
- Add strategy selector (`Akıllı Orkestrasyon` default vs `Sıralı Fallback`), one-click "Önerilen Akıllı Zincir" auto-fill, and strategy badges in `desktop/src/pages/GatewayKeysPage.tsx`.

## Out of scope

- Remote LLM calls for routing classification (scoring is 100% local and offline).

## Affected files

- `internal/proxy/orchestrator.go`, `internal/proxy/server.go`, `internal/proxy/server_test.go`
- `cmd/gateway.go`
- `desktop/src/pages/GatewayKeysPage.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] `smart_orchestrate` complexity scorer, quota-aware downshift, and unit tests implemented in `internal/proxy/` (`internal/proxy` passed 0.593s).
- [x] GUI Combo builder exposes `smart_orchestrate` / `priority_fallback` selector, 1-click smart chain auto-fill, and strategy badges, synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.81s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.81s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`internal/proxy` 0.593s including `TestSmartOrchestrateComplexityAndQuotaDownshift`).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 178 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
