---
id: "TASK-0019"
title: "Add customizable role-based Combo orchestration (plan, code, debug, fast)"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add customizable role-based Combo orchestration (plan, code, debug, fast).

## Scope

- Add optional `Role` (`plan`, `code`, `debug`, `fast`, or `""` for auto) to `db.ComboStep` (`steps_json`).
- Add offline zero-latency `DetectRequestIntent(rawBody []byte) string` in `internal/proxy/orchestrator.go` and match explicit step roles first in `OrderComboStepsForSmartOrchestration` (falling back to cost-tier complexity scoring when no explicit role matches, and preserving quota downshift & cross-provider failover).
- Add per-step role dropdown (`Oto`, `Plan / Düşünme`, `Kod Yazma`, `Debug / İnceleme`, `Hızlı / Basit`) in `GatewayKeysPage.tsx`, pre-assign roles in `Önerilen Akıllı Zincir`, and show role badges on saved combos.

## Out of scope

- Remote classifier LLM calls.

## Affected files

- `internal/db/gateway_store.go`
- `internal/proxy/orchestrator.go`, `internal/proxy/server_test.go`
- `desktop/src/lib/types.ts`, `desktop/src/pages/GatewayKeysPage.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] `ComboStep.Role` and `DetectRequestIntent` role-based routing implemented and unit-tested (`internal/proxy` passed 0.450s).
- [x] Desktop Combo builder exposes per-step role dropdown, auto-role preset, and role badges, synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.68s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.68s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`internal/proxy` 0.450s including role-based `plan`/`code`/`debug`/`fast` tests).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 179 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
