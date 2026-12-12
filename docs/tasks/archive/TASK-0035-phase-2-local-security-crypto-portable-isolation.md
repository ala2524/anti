---
id: "TASK-0035"
title: "Phase 2: Local security, crypto & portable isolation hardening"
status: completed
schemaVersion: 2
dependencies:
  []
createdAt: "2026-12-12"
completedAt: 2026-12-12
---


## Purpose

Implement: Phase 2: Local security, crypto & portable isolation hardening.

## Scope

- 3-layer loopback defense for `anti-gui` (`Host` allowlist, Go `http.NewCrossOriginProtection()`, CSPRNG `X-Anti-Token` meta + `HttpOnly; SameSite=Strict` `anti_session` cookie).
- `POST /api/backup/portable-zip` with `Cache-Control: no-store` and `VACUUM INTO` consistent SQLite snapshot; `bridge.ts` token injection & Blob download.
- `/api/run` flag injection defense, strict email checks, UNC/`..` escape prevention in `handleConfig` & `handleOpenFolder`, `os.CreateTemp` atomic writes.
- SSRF validation (`ValidateProviderBaseURL`, link-local/metadata dialer control hook, `SanitizeExtraHeaders`), `combo/*` & Fast-Lane `AllowedModels`/pinned enforcement, `AllowedConnections` patch support, exact proxy CORS reflection.
- Portable isolation hardening (`paths.go`, `crypto.go`), DB/WAL/backup `0600`/NTFS DACL (`acl_windows.go`, `acl_other.go`), plaintext import re-encryption, macOS `security -i`, Windows credstore rollback preservation, Google OAuth PKCE S256 & `FetchUserInfo` precedence, `device.go` strict host allowlist + `sync.Once`, `browser.go` `ProfileDir` check.

## Out of scope

- Phases 3–5 (Protocol translators, UX/CLI, Frontend perf).

## Affected files

- `cmd/anti-gui/security.go`, `security_test.go`, `main.go`, `runner.go`, `runner_test.go`, `gateway_handlers.go`
- `desktop/src/lib/bridge.ts`, `desktop/src/pages/AliasesPage.tsx`
- `internal/provider/openai_compat.go`, `internal/proxy/server.go`
- `internal/paths/paths.go`, `internal/crypto/crypto.go`, `acl_windows.go`, `acl_other.go`
- `internal/db/db.go`, `internal/credstore/credstore.go`, `credstore_windows.go`
- `internal/api/api.go`, `internal/device/device.go`, `internal/browser/browser.go`

## Required tests

- `go vet ./...`
- `go test -timeout 30s -count=1 ./...`
- `cd desktop && npx tsc --noEmit`

## Acceptance criteria

- [x] Implementation matches scope.
- [x] Test plan executed with pass counts recorded.

## Test steps

1. Run `go vet ./...`, `go test -timeout 30s -count=1 ./...`, and `npx tsc --noEmit` verifying all 18 Go packages including `TestSecurityMiddlewareDefenseLayers`.

## Risks

- Reverted quickly via commit if needed.

## Rollback plan

Focused commit revert.

## Completion notes

- `go vet ./...`: exited 0.
- `go test -timeout 30s -count=1 ./...`: all 18 Go packages passed (`cmd` 4.06s, `cmd/anti-gui` 1.55s, `internal/api` 0.83s, `internal/db` 1.31s, `internal/provider` 0.20s, `internal/proxy` 0.54s, etc.).
- `npx tsc --noEmit`: exited 0.
