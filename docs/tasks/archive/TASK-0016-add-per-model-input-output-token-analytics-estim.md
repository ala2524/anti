---
id: "TASK-0016"
title: "Add per-model input/output token analytics, estimated cost pricing, and time-series charts in Usage page"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add per-model input/output token analytics, estimated cost pricing, and time-series charts in Usage page.

## Scope

- Add per-model reference pricing catalog (`internal/provider/pricing.go`) with input/output $/1M rates for GPT-6, GPT-5, GPT-4.1/4o, Claude, DeepSeek, Gemini, Groq/Mistral/xAI, and $0 local models.
- Extend `QueryProxyUsageSummary` in `internal/db/gateway_store.go` with `ByModel` (grouped by `provider/model`) and `TimeSeries` (hourly/daily buckets of requests, input tokens, output tokens, and errors).
- Enrich `GET /api/gateway/usage` in `cmd/anti-gui/gateway_handlers.go` with estimated API value/cost (`estimated_cost_usd`, `input_price_per_m`, `output_price_per_m`) per model, per log entry, and overall.
- Upgrade `desktop/src/pages/GatewayUsagePage.tsx` with Input/Output token KPI cards, Estimated Cost/Value ($) card, interactive stacked bar chart (Input vs Output tokens & Requests over time), per-model usage/token/pricing breakdown bars & table, and detailed Input/Output + Cost columns in request logs.

## Out of scope

- Real-time billing API calls to external providers (costs are computed offline from local token counts and reference per-1M rates).

## Affected files

- `internal/provider/pricing.go`, `internal/provider/provider_test.go`
- `internal/db/gateway_store.go`
- `cmd/anti-gui/gateway_handlers.go`
- `desktop/src/lib/types.ts`, `desktop/src/pages/GatewayUsagePage.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] DB `ByModel` & `TimeSeries` queries and `internal/provider/pricing.go` cost estimator implemented and unit-tested (`TestEstimateModelCostUSD` passed).
- [x] `GET /api/gateway/usage` enriches summary, model breakdown, and logs with pricing & estimated cost.
- [x] `GatewayUsagePage.tsx` renders Input/Output token KPIs, stacked time-series chart, model pricing/usage breakdown, and synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 2.67s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (2.67s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`internal/provider` 0.187s including `TestEstimateModelCostUSD`, `internal/db` 0.759s, `cmd/anti-gui` 1.005s).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 175 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
