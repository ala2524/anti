---
id: "TASK-0023"
title: "P1: Add universal Anthropic Messages API (/v1/messages) to local gateway"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: P1: Add universal Anthropic Messages API (/v1/messages) to local gateway.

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

1. 

## Risks

- 

## Rollback plan

Focused commit revert.

## Completion notes

- Added `internal/proxy/anthropic.go` with `/v1/messages` (sync + SSE streaming with `thinking_delta`, `text_delta`, `input_json_delta`, tool calls, system blocks) and `/v1/messages/count_tokens`.
- Wired `/v1/messages` and `/v1/messages/count_tokens` + `Anthropic-Version`/`Anthropic-Beta` CORS headers into `internal/proxy/server.go`.
- `go test ./internal/proxy/...`: passed (`TestAnthropicMessagesAndCountTokens` + all existing proxy tests OK in 0.532s).
