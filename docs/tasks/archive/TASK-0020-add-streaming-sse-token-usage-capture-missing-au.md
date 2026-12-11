---
id: "TASK-0020"
title: "Add streaming SSE token usage capture, missing-auth warning banner, and live Codex default slugs"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement: Add streaming SSE token usage capture, missing-auth warning banner, and live Codex default slugs.

## Scope

- Capture `prompt_tokens`/`input_tokens` and `completion_tokens`/`output_tokens` from streaming SSE chunks (`"usage"`) in `internal/proxy/server.go` (`writeStreamOrJSON`) and persist them to `proxy_usage_logs` after streaming completes (works across Codex Chat/Responses and all OpenAI-compatible providers).
- Display a red `OAuth Yenile Gerekli` badge/banner in `GatewaySidebar.tsx` and `GatewayConnectionsPage.tsx` whenever a connection has `auth_type !== "none"` and `!has_auth` (e.g. `.mk` mismatch).
- Align `registry.go` Codex fallback defaults and `GatewayKeysPage.tsx` smart chain preset with real live Codex slugs (`gpt-6.2-astra`, `gpt-6.2-sol`, `gpt-6.1-terra`, `gpt-6-luna`).

## Out of scope

- Changes to Antigravity (`AGM`) accounts.

## Affected files

- `internal/proxy/server.go`, `internal/proxy/server_test.go`
- `internal/provider/registry.go`
- `desktop/src/components/GatewaySidebar.tsx`, `desktop/src/pages/GatewayConnectionsPage.tsx`, `desktop/src/pages/GatewayKeysPage.tsx`
- `cmd/anti-gui/ui/*`

## Required tests

- `cd desktop; npx tsc --noEmit; npm run build`
- `go vet ./...`
- `go test -count=1 ./...`
- `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`

## Acceptance criteria

- [x] Streaming SSE token usage capture implemented and unit-tested in `internal/proxy/` (`TestExtractSSELineUsage` passed).
- [x] Missing-auth warning banner and real live Codex default slugs implemented in GUI/registry and synced to `cmd/anti-gui/ui/` (`tsc --noEmit && vite build` passed in 3.02s).
- [x] All Go, TypeScript, and ACKit quality gates pass cleanly.

## Test steps

1. Build `desktop/` and sync to `cmd/anti-gui/ui/`.
2. Run `go vet ./...`, `go test -count=1 ./...`, `ackit doctor`, `ackit task doctor`, `ackit scan --ci`, `ackit readiness`.

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- `npx tsc --noEmit && npm run build`: passed (3.02s) and synced `desktop/dist/*` to `cmd/anti-gui/ui/`.
- `go vet ./...` & `go test -count=1 ./...`: all 17 Go packages passed (`cmd/anti-gui` 0.891s, `internal/proxy` 0.488s including `TestExtractSSELineUsage` and free-port proxy lifecycle tests).
- `ackit doctor`, `ackit task doctor`: all checks passed.
- `ackit scan --ci`: 180 files scanned, 0 active, 0 suppressed.
- `ackit readiness`: 97/100 (pass).
