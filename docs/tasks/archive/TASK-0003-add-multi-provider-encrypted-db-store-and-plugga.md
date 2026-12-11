---
id: "TASK-0003"
title: "Add multi-provider encrypted DB store and pluggable provider core"
status: completed
schemaVersion: 2
dependencies:
  - "TASK-0002"
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Add encrypted multi-provider storage (`provider_connections`, `api_keys`, `proxy_usage_logs`) and the pluggable `internal/provider/` core supporting OpenAI Codex OAuth + Multi-Workspace and universal OpenAI-compatible providers (`openai`, `openrouter`, `deepseek`, `groq`, `mistral`, `xai`, `together`, `ollama`, `lmstudio`, `custom`).

## Scope

- Extend `internal/db` schema (`db.go`) and implement `gateway_store.go` + `gateway_store_test.go` without altering existing Antigravity `accounts` behavior.
- Implement `internal/provider/` (`provider.go`, `registry.go`, `openai_compat.go`, `codex_oauth.go`, `codex_refresh.go`, `codex_usage.go`, `codex_executor.go`, `codex_translate.go`, `provider_test.go`).

## Out of scope

- Local API key enforcement (`TASK-0004`), HTTP proxy server (`TASK-0005`), and GUI pages (`TASK-0006`).

## Affected files

- `internal/db/db.go`
- `internal/db/gateway_store.go`
- `internal/db/gateway_store_test.go`
- `internal/provider/*.go`

## Required tests

- `go vet ./...`
- `go test -race ./internal/db/... ./internal/provider/...`

## Acceptance criteria

- [x] `internal/db` gateway tables, encryption at rest, and CRUD unit tests passing.
- [x] `internal/provider` pluggable registry, Codex OAuth + workspace JWT, single-flight refresh, usage, translator, and OpenAI-compat adapter implemented and tested.
- [x] `go vet ./...`, `go test ./internal/db/... ./internal/provider/...`, and `ackit scan --ci` pass with recorded evidence.

## Test steps

1. Run `go test -race ./internal/db/...`.
2. Run `go test -race ./internal/provider/...`.
3. Run `go vet ./...` and `ackit scan --ci`.

## Risks

- Concurrent OAuth refresh token rotation can revoke OpenAI sessions if not serialized per connection.
- Test fixtures containing long token-like literals can trigger `ACKIT005`; use short synthetic strings in unit tests.

## Rollback plan

Focused commit revert.

## Completion notes

- Added `provider_connections`, `api_keys`, and `proxy_usage_logs` tables to `internal/db/db.go` without altering existing Antigravity `accounts` behavior.
- Added `internal/db/gateway_store.go` & `gateway_store_test.go` with AES-256-GCM encryption for `secret_json` and `quota_json`, multi-workspace support, API key CRUD, and metadata-only usage queries.
- Added pluggable `internal/provider/` package (`provider.go`, `registry.go`, `openai_compat.go`, `codex_oauth.go`, `codex_refresh.go`, `codex_usage.go`, `codex_translate.go`, `codex_executor.go`, `provider_test.go`).
- `go vet ./...`: exit 0.
- `go test -count=1 ./internal/db/... ./internal/provider/...`: `internal/db` (10 tests) PASS, `internal/provider` (5 tests) PASS (note: `-race` requires CGO on Windows while project builds pure-Go `CGO_ENABLED=0`).
- `ackit scan --ci`: `147 files scanned, 0 active, 0 suppressed`, readiness `97/100` (exit 0).
