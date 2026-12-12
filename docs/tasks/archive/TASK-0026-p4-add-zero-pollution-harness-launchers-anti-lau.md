---
id: "TASK-0026"
title: "P4: Add zero-pollution harness launchers (anti launch claude/codex/env) and GUI quick-connect"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: P4: Add zero-pollution harness launchers (anti launch claude/codex/env) and GUI quick-connect.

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

- Added `cmd/launch.go` (`anti launch claude`, `anti launch codex`, `anti launch env`) and `cmd/launch_test.go`.
- Added Claude Code (`/v1/messages` + `anti launch claude`) and Codex CLI (`anti launch codex`) quick-connect snippets in `desktop/src/pages/GatewayKeysPage.tsx`.
- `go test -v ./cmd/... -run TestLaunchClaudeCodexAndEnv`: passed (0.03s).
