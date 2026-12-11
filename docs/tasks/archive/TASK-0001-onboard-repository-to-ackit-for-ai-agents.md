---
id: "TASK-0001"
title: "Onboard repository to ACKit for AI agents"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-11"
completedAt: 2026-12-11
---


## Purpose

Analyze the `anti` repository and configure ACKit so AI coding agents manage project rules, task tracking, context packs, and verification gates consistently.

## Scope

- Initialize ACKit managed instruction files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`) and built-in skills under `.agents/skills/`.
- Author project-specific rules and architecture guidance in `AGENTS.md` (preserving the ACKit managed block).
- Add `ackit.yml` excluding generated build artifacts and lockfiles from scans and setting default workflow profile.
- Ignore local `.ackit/` cache in `.gitignore`.
- Run ACKit quality gates (`ackit config check`, `ackit doctor`, `ackit task doctor`, `ackit scan`, `ackit readiness`, `ackit optimize`, `ackit pack`) and Go verification (`go vet ./...`, `go test ./...`).

## Out of scope

- Refactoring Go application logic or desktop frontend source code.
- Modifying GitHub Actions workflows (`.github/workflows/*.yml`).

## Affected files

- `AGENTS.md`
- `CLAUDE.md`
- `GEMINI.md`
- `.github/copilot-instructions.md`
- `.agents/skills/ackit-*/**`
- `ackit.yml`
- `.gitignore`
- `docs/tasks/active/TASK-0001-onboard-repository-to-ackit-for-ai-agents.md`

## Required tests

- `ackit config check`
- `ackit doctor`
- `ackit task doctor`
- `ackit scan --ci`
- `ackit readiness`
- `go vet ./...`
- `go test ./...`

## Acceptance criteria

- [x] ACKit initialized with managed instruction files and 4 built-in skills.
- [x] `ackit.yml`, `.gitignore`, and project-specific `AGENTS.md` rules configured and validated.
- [x] ACKit quality gates (`doctor`, `task doctor`, `scan`, `readiness`) and Go tests pass with recorded evidence.

## Test steps

1. Run `ackit config check` and `ackit policy check`.
2. Run `ackit doctor` and `ackit task doctor`.
3. Run `ackit scan --ci` and `ackit readiness`.
4. Run `go vet ./...` and `go test ./...`.

## Risks

- Overly broad `scan.exclude` patterns could hide real secrets; restrict excludes strictly to generated UI assets, lockfiles, and local caches.
- Editing inside `<!-- ackit:managed:start -->` blocks breaks `ackit sync --check`; keep custom project rules outside the managed block.

## Rollback plan

Focused commit revert.

## Completion notes

- `ackit init`: created `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, and 4 built-in skills under `.agents/skills/` (`ackit-workflow`, `ackit-context-optimization`, `ackit-scan-and-fix`, `ackit-policy-authoring`).
- `ackit config check`: `ackit.yml OK — schemaVersion 1, digest 130a4bb6e03e` (exit 0).
- `ackit policy check`: `policy OK — chain (0), digest ac0cacd0dc3b` (exit 0).
- `ackit doctor`: `config: valid`, `tasks: integrity OK`, `skills: 4 skill(s) OK`, `managed assets: up-to-date` (exit 0).
- `ackit task doctor`: `task set integrity OK` (exit 0).
- `ackit sync --check`: all ACKit-owned managed assets up-to-date (exit 0).
- `ackit readiness`: `96/100` (Instructions 100, Security 95, Context Efficiency 85, Task Hygiene 100, Skills 100, Policy 100; up from 90/100).
- `ackit scan`: 134 files scanned, 0 CRITICAL, 0 HIGH, 14 MEDIUM (13 `ACKIT070` mutable GitHub Actions refs in `.github/workflows/*.yml`, 1 `ACKIT005` synthetic test URL in `internal/api/api_test.go:679`; down from 300 active findings / 1 HIGH). Tracked for follow-up in `TASK-0002`.
- `ackit pack --task TASK-0001 --max-tokens 12000 --format json`: deterministic pack generated (11982/12000 est. tokens, exit 0).
- `go vet ./...`: exit 0.
- `go test ./...`: 14/14 packages passed (exit 0).

