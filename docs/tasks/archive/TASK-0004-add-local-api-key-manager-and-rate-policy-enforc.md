---
id: "TASK-0004"
title: "Add local API key manager and rate/policy enforcement"
status: completed
schemaVersion: 2
dependencies:
  - "TASK-0003"
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Implement `internal/apikey` for generating, hashing (`anti_sk_...`), authenticating, and enforcing per-key rate limits (sliding-window RPM, daily request cap) and provider/model allowlists.

## Scope

- `internal/apikey/apikey.go`
- `internal/apikey/apikey_test.go`

## Out of scope

- HTTP proxy server (`TASK-0005`) and GUI pages (`TASK-0006`).

## Affected files

- `internal/apikey/apikey.go`
- `internal/apikey/apikey_test.go`

## Required tests

- `go vet ./...`
- `go test -count=1 ./internal/apikey/...`
- `ackit scan --ci`

## Acceptance criteria

- [x] `internal/apikey` implemented (`GenerateKey`, `Authenticate`, `AuthorizeRequest`, sliding-window RPM, daily cap, allowlists).
- [x] Unit tests, `go vet ./...`, and `ackit scan --ci` pass with recorded evidence.

## Test steps

1. Run `go test -count=1 -v ./internal/apikey/...`.
2. Run `go vet ./...` and `ackit scan --ci`.

## Risks

- Race conditions in sliding-window RPM counter; protect per-key timestamps under mutex.

## Rollback plan

Focused commit revert.

## Completion notes

- Added `internal/apikey/apikey.go` & `internal/apikey/apikey_test.go` (`GenerateKey`, SHA-256 `HashKey`, `Authenticate`, `AuthorizeRequest` with provider/model allowlists, UTC daily cap, and mutex-protected sliding-window RPM enforcement).
- `go vet ./...`: exit 0.
- `go test -count=1 -v ./internal/apikey/...`: PASS (0.100s).
- `ackit scan --ci`: `150 files scanned, 0 active, 0 suppressed`, readiness `97/100` (exit 0).
