---
id: "TASK-0036"
title: "Phase 3: Protocol fidelity, smart orchestration & proxy performance"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 3: Protocol fidelity, smart orchestration & proxy performance.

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

1. Run `go vet ./...` and `go test -timeout 30s -count=1 ./...` across all packages.

## Risks

- Subtle SSE framing regressions across Anthropic/Responses/Chat adapters; mitigated via unit tests covering `event: error`, tool blocks, multi-provider smart orchestration, 413 limits, and routing headers.

## Rollback plan

Focused commit revert.

## Completion notes

- Protocol fidelity (`internal/proxy/anthropic.go`, `internal/provider/antigravity_acp.go`, `codex_translate.go`, `codex_oauth.go`, `codex_executor.go`):
  - Anthropic: `MaxBytesReader` on `/v1/messages/count_tokens`, `thinking` -> `reasoning_effort`, `disable_parallel_tool_use` -> `parallel_tool_calls: false`, structured `tool_result` extraction, concurrent/interleaved tool block buffering in SSE translation, `event: error` emission on chunk/scanner errors, and `*provider.UpstreamError` status + `Retry-After` mapping.
  - ACP & Codex: Responses SSE framing (`response.created`, `response.output_text.delta`, `response.completed`) in `antigravity_acp.go`; rewind reset and delta prompt assistant-turn stripping; Codex SSE scanner error handling, write error abort, `reasoning_summary_text.delta`, 64-event/512KB peek cap, JWT `exp` parsing (`DecodeJWTPayload`), single 401 forced-refresh retry, and shared `defaultCodexHTTPClient` connection pool.
- Smart orchestration, Fast-Lane & proxy runtime (`internal/provider/pricing.go`, `internal/proxy/orchestrator.go`, `fastlane.go`, `server.go`, `internal/provider/openai_compat.go`, `internal/db/gateway_store.go`):
  - Added Gemini 4 (`gemini-4-carbon`, `gemini-4-neon`, `gemini-4-hydrogen`) and Claude 5.5 pricing rules with prefix-before-contains matching; enabled multi-provider smart orchestration in `OrderComboStepsForSmartOrchestration` and recognized `xhigh` + user-only short turn lengths.
  - Extended Fast-Lane to handle `[]any` content blocks and `/v1/responses` `input`, deferring `fastLaneHitCount` + `X-Anti-Fast-Lane` until actual execution success, plus `X-Anti-Provider` / `X-Anti-Model` / `X-Anti-Workspace` response headers.
  - Added `http.MaxBytesReader` (413), `IdleTimeout: 60s` + cancelable `BaseContext`, `ReleaseDailySlot` on early routing returns, linear `[]byte` buffering + write-error abort in `writeStreamOrJSON`, `Content-Type` JSON-vs-SSE guard in `openai_compat.go`, and throttled 60-day `proxy_usage_logs` retention pruning.
- Verification (`go vet ./... && go test -timeout 30s -count=1 ./...`): exit 0, all 18 Go packages passed (`cmd`, `cmd/anti-gui`, all `internal/*`).
