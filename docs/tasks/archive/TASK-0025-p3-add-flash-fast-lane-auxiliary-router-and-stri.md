---
id: "TASK-0025"
title: "P3: Add Flash fast-lane auxiliary router and strict no-silent-downgrade policy"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: P3: Add Flash fast-lane auxiliary router and strict no-silent-downgrade policy.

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

- Added `internal/proxy/fastlane.go` (`DetectFastLaneTask`, `SelectFastLaneModel`, `FastLaneEnabled`, `FastLaneHits`) and `internal/proxy/fastlane_test.go`.
- Wired Flash fast-lane detection into `internal/proxy/server.go` with `X-Anti-Fast-Lane` response/control header while preserving strict no-silent-downgrade for normal/tool-bearing coding turns.
- `go test ./internal/proxy/...`: passed (`TestFastLaneDetectionAndSelection` + all proxy tests OK in 0.484s).
