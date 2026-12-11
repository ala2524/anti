---
id: "TASK-0002"
title: "Pin GitHub Actions SHAs and clean up ACKIT005 test fixture"
status: completed
schemaVersion: 2
dependencies:
  - "TASK-0001"
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Resolve the 14 remaining medium findings reported by `ackit scan --ci` so the CI scan gate exits 0 with zero active findings.

## Scope

- Pin mutable GitHub Actions refs (`@v4`, `@v5`, `@v2`) to full commit SHAs with version comments in `.github/workflows/ci.yml` and `.github/workflows/release.yml` (13 `ACKIT070` findings).
- Restructure the synthetic long URL fixture in `internal/api/api_test.go:679` (or document an explicit inline `# ackit-ignore:ACKIT005` if appropriate) so it does not trigger high-entropy secret advisories (`ACKIT005`).

## Out of scope

- Changing CI job steps or release artifact formats.
- Weakening ACKit scan rules or CI severity thresholds.

## Affected files

- `.github/workflows/ci.yml`
- `.github/workflows/release.yml`
- `internal/api/api_test.go`

## Required tests

- `ackit scan --ci`
- `ackit readiness`
- `go test ./internal/api/...`

## Acceptance criteria

- [x] All 13 `ACKIT070` mutable GitHub Actions refs pinned to commit SHAs.
- [x] `ACKIT005` advisory in `internal/api/api_test.go:679` resolved cleanly.
- [x] `ackit scan --ci` exits 0 and `go test ./internal/api/...` passes with recorded evidence.

## Test steps

1. Run `ackit scan --ci`.
2. Run `ackit readiness` and `ackit doctor`.
3. Run `go test ./internal/api/...`.

## Risks

- Pinning an incorrect GitHub Actions commit SHA could break CI workflows; verify each SHA against the official release tag before committing.

## Rollback plan

Focused commit revert.

## Completion notes

- Pinned all 13 GitHub Actions references across `.github/workflows/ci.yml` (4) and `.github/workflows/release.yml` (9) to verified commit SHAs resolved via `git ls-remote --tags`:
  - `actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4`
  - `actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff # v5`
  - `actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020 # v4`
  - `actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02 # v4`
  - `actions/download-artifact@d3f86a106a0bac45b974a628896c90dbdf5c8093 # v4`
  - `softprops/action-gh-release@3bb12739c298aeb8a4eeaf626c5b8d85266b0e65 # v2`
- Restructured `longValURL` in `internal/api/api_test.go:679` using `strings.Repeat("test-payload-", 20)` so the synthetic >240-char test URL does not trigger `ACKIT005`.
- `ackit scan --ci`: `135 files scanned, 0 active, 0 suppressed, 0 suppression audit advisory(s)` (exit 0).
- `ackit readiness`: `97/100` (Instructions 100, Security 100, Context Efficiency 85, Task Hygiene 100, Skills 100, Policy 100).
- `ackit doctor`: all checks passed (exit 0); `ackit task doctor`: `task set integrity OK` (exit 0).
- `go vet ./...`: exit 0; `go test ./internal/api/...`: PASS (exit 0, including `TestValidationRequiredAndAccountChooser`).
