# Security Testing and Assurance Plan

- **Status:** Day 1 controls have automated tests and local scan evidence recorded in
  [PROJECT_STATE.md](../../PROJECT_STATE.md). Tests for signaling, cryptography, and the data plane are specified
  below and **not yet implemented**; they become merge gates in the milestones that introduce the feature.
- **Related:** [SECURITY.md](../SECURITY.md) · [THREAT_MODEL.md](../THREAT_MODEL.md) ·
  [CRYPTOGRAPHY.md](CRYPTOGRAPHY.md) · [DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md) ·
  [SIGNALING_V1.md](../protocols/SIGNALING_V1.md)

## 1. Principles

- A security claim is not made in docs or UI until a test or scan exercises it and [PROJECT_STATE.md](../../PROJECT_STATE.md)
  records the command, result, environment, and commit.
- Negative tests are first-class: rejections must assert the error code, that no state mutation occurred, and
  that no secret leaked to logs or responses.
- Tests never disable TLS/authentication/host checks to make a case pass; test-only seams (injected clock, fake
  writer, injected RNG) stay in test code or pure functions and never weaken production configuration.
- Findings are not suppressed silently. Any accepted risk is recorded with CVE/rule, rationale, compensating
  control, owner, and review expiry in [PROJECT_STATE.md](../../PROJECT_STATE.md). No suppressions exist today.

## 2. Implemented Day 1 evidence

| Area | What the automated tests assert | Where |
| --- | --- | --- |
| Config fail-closed | `PEERDROP_ENV` required; production requires explicit listener and `https://` origins; wildcard/credential/path/query/fragment origins rejected; duplicate origins deduped; `LOG_LEVEL=debug` rejected in production; duration/integer ranges; read-header ≤ read timeout; listener validation; errors mention variable names without echoing unrelated values | `services/signaling/internal/config/config_test.go` |
| Origin gate | `/ws` rejects missing, duplicate, malformed, `null`, lookalike subdomain, and unlisted origins with `403 ORIGIN_NOT_ALLOWED`; exact allowlisted origin (case/default-port normalized) receives `501 NOT_IMPLEMENTED`; security headers present on all responses | `internal/httpserver/server_test.go` |
| HTTP surface | `/healthz` 200 shape; `/readyz` 200 → 503 draining after `Shutdown`; `405` + `Allow` for POST/PUT/DELETE; HEAD accepted; unknown paths JSON 404 `NOT_FOUND`; no path/query/header leak in logs; rejected `/ws` logged only with allowlisted route/method/status/IP fields | `internal/httpserver/server_test.go` |
| Logging | Production JSON, level filtering, service field; development text; no payloads logged by current handlers | `internal/logging/logger_test.go`, `internal/httpserver/server_test.go` |
| Health probe | `-healthcheck` accepts only expected 200 JSON, rejects redirects, non-200, malformed bodies, invalid URLs, timeouts/cancel; exit codes verified by `cmd/server/main_test.go` | `internal/healthprobe/probe_test.go`, `cmd/server/main_test.go` |
| Invitation handling | 32-byte tokens → canonical 43-char base64url; rejects padding/non-canonical trailing bits; rejects query-string secrets and extra path segments; `replaceState` strips fragment; injected CSPRNG required; `wipeBytes` zeros buffers | `apps/web/src/features/pairing/invitation.test.ts` |
| Session state | Full transition matrix equals documented matrix; all illegal pairs rejected (`INVALID_TRANSITION`/`TERMINAL_STATE`); terminal immutability; cannot skip authentication; recovery must pass through `RECONNECTING` | `apps/web/src/domain/sessionMachine.test.ts` |
| Capability detection | All five required capabilities must be present; secure context required; real `createDataChannel`, Web Crypto methods, IndexedDB, File/Blob/ArrayBuffer required; OPFS and File System Access optional | `apps/web/src/lib/browserCapabilities.test.ts` |
| App shell | Honest "Foundation preview" notice; live health check request shape (`/healthz`, `no-store`, `omit` credentials); offline state + Retry; accessible security dialog open/close; Re-run check makes no network call | `apps/web/src/app/App.test.tsx` |
| E2E shell | Real Go server behind Vite proxy: title, hero, live "Signaling online" badge, seven capability items, preview notice, Radix dialog opens/Escape closes | `apps/web/tests/e2e/app.spec.ts` |
| Supply chain / secrets / images | Lockfile install, npm audit, govulncheck, license allowlist checker, Go stdlib-only assertion, gitleaks, Trivy HIGH/CRITICAL (fixable) on three images, Compose config and Caddyfile validation | `scripts/`, `.github/workflows/ci.yml`, local results in `PROJECT_STATE.md` |

## 3. Planned Day 2 — signaling and TURN

Target: `internal/protocol`, `internal/room`, `internal/ratelimit`, `internal/turn`, WebSocket handler.

| Category | Required tests |
| --- | --- |
| Origin/upgrade | Missing/duplicate/unlisted `Origin` rejected before upgrade; query string rejected; wrong method 405; missing/wrong `Sec-WebSocket-Version` 400; no upgrade when draining (503); `Sec-WebSocket-Protocol` not echoed |
| Message parsing | Valid golden fixtures per message type; reject invalid UTF-8, trailing data, duplicate JSON keys, unknown fields, unknown types, wrong `v`, non-object payload, deep nesting, booleans/floats for integers, `-0`, oversize > 65,536 bytes **before JSON decode**; reject binary frames (close 1003) |
| Identity/authorization | Client-supplied role/sender fields rejected; every message checked against connection slot role and room state; non-member cannot relay, obtain TURN credentials, or close/mutate a room; third join gets `ROOM_FULL` without changing membership; transient disconnect during grace still reserves the slot |
| Room lifecycle | Create → join → offer → answer → leave; duplicate create/join; offer/answer out of order or by wrong role; second offer/answer; ICE before offer/after cap (64/direction); TTL, idle timeout, reconnect grace using injected clock (no sleeps); sweeper removes rooms; `session.resume` token hash comparison, wrong token, live-slot resume rejected, grace expiry notifies peer; no state survives restart; drain closes rooms with `server_shutdown` |
| Rate/abuse limits | Token-bucket boundary tests at limit, burst, refill, and expiry for upgrades/create/join/messages/ICE/TURN; 429/`RATE_LIMITED`; slow-consumer outbound queue bounded and disconnect behavior; max rooms/connections enforced; rate-limit maps do not grow unbounded |
| Trusted proxy | Forwarded headers ignored by default; accepted only from configured proxy CIDRs and only when direct peer is trusted; spoofed `X-Forwarded-For` chains select the correct client; tests cover IPv4/IPv6 and malformed values |
| TURN credentials | Known-answer HMAC vectors for `username`/`credential`; 600 s TTL; never issued to non-members or in illegal states; secret loaded from file, missing/short/non-hex secret fails startup; secret and credential values never appear in logs or error responses; rotation behavior documented/tested |
| Log privacy | For every WS event and error path, assert logs contain no SDP/ICE, tokens, transferId raw, credentials, message payloads, origin values, query strings, or headers; fixed event/field allowlist |
| Fuzzing | `go test -fuzz` targets for envelope/JSON decoder and SDP/ICE/candidate validators; seed corpus includes fixtures; no panics, no unbounded allocation, bounded time per input (CI smoke run; nightly optional) |

Race detector (`go test -race ./...`) is mandatory in CI for all Go packages.

## 4. Planned Day 3 — cryptography and peer verification

Target: `apps/web/src/crypto`, DataChannel handshake, safety-code UI.

| Category | Required tests |
| --- | --- |
| Known-answer vectors | Fixed P-256 key pairs → expected ECDH shared secret `Z`; canonical transcript bytes and `transcriptHash`; `pairingSalt`; HKDF outputs for every label; confirmation MACs per role. Vectors generated independently (for example with Node `crypto` or Go) and published in a fixture file; TypeScript and Go tests consume the same fixture if Go ever verifies/handshakes (Go does not need ECDH for signaling). |
| Safety code | Fixed seed → known groups (document the zero-seed vector in [CRYPTOGRAPHY.md](CRYPTOGRAPHY.md) §8); deterministic collision with rejection threshold exhausts a block and advances counter; rejection branch covered; output formatting four groups of four. |
| Handshake negatives | Wrong role; swapped public keys/nonces; key not 65 bytes or not `0x04`; off-curve point; non-canonical base64url; duplicate hello; wrong version; unknown field; oversized/malformed JSON; invalid peer confirm MAC; timeout at 15 s; user abort on either side. Each asserts channel closes, keys/transcript dropped, state terminal, and no manifest accepted. |
| Key/nonce properties | Directional keys differ; nonce prefixes differ; counter starts at 0 for `verify.confirm`; counter increments across control and chunk frames; seals with same key never reuse a nonce; counter boundary terminates before `0xFFFFFFFF` (test via injected counter near max); imported/derived keys are non-extractable where supported. |
| Frame negatives | Truncated header; length < 69; length > 65,604; `payloadLen` below/above per-type bound; trailing bytes; wrong version; unknown frameType; non-zero flags; wrong `transferId`; wrong `seq`; modified header/AAD; modified ciphertext/tag; wrong-direction/reflected frame. Each must fail closed without emitting plaintext or advancing expected counter. |
| Phase/type rules | Binary frame before handshake complete rejected; text frame after handshake complete rejected; chunk before `manifest.accept` rejected; second proposal/accept/reject rejected; control after completion rejected. |
| Browser CryptoKey checks | In Chromium E2E, inspect key usages/extractability and confirm no raw key export path exists in app code. Other browsers when tested. |

## 5. Planned Day 4 — transfer, consent, storage, cleanup

| Category | Required tests |
| --- | --- |
| Manifest validation | 0 files, 65 files, unsupported `chunkSize`, wrong `chunkCount`, total mismatch/overflow, size limit, names with NUL/control chars/`/`/`\`/`.`/`..`/trailing dot or space/unpaired surrogates, > 255 bytes, missing digest ≤ 64 MiB, digest present > 64 MiB, wrong digest algorithm, wrong transferId, unknown fields. |
| Consent enforcement | Receiver rejection sends `manifest.reject`, sender sends zero FILE_CHUNK frames; no chunk accepted before accept; accepting side writes only after local acceptance; `manifest.propose` before `READY` impossible. |
| Byte-exact E2E | Two isolated browser contexts in Playwright (separate contexts, not pages sharing storage/cache): single file, multiple files, empty file, 1-byte file, exact 64 KiB boundary, 64 KiB + 1, and a large file (bounded for CI). Compare SHA-256 of saved/downloaded output with source; verify displayed completion only after real completion. |
| Backpressure | Throttled/slow receiver: assert sender awaits capacity before each `send`, `bufferedAmount` stays within a bounded ceiling, no unbounded queue growth, transfer still completes or times out cleanly. |
| Failure/cleanup | Tampered frame mid-transfer aborts both sides with no verified completion; cancel from sender and from receiver at each phase; receiver write failure; channel close; peer tab close; handshake timeout; digest mismatch discards output and sends error; cleanup idempotent (timers/listeners/workers closed, object URLs revoked, writers aborted, staging removed, keys dropped). |
| Storage privacy | Static/runtime assertion that no secret (pairing secret, keys, tokens) touches `localStorage`, `sessionStorage`, IndexedDB, cookies, OPFS, or console; IndexedDB only holds non-secret bookkeeping; OPFS staging cleared on all terminal paths; capability paths tested for direct-to-disk, OPFS, and Blob fallback. |
| Save safety | Rendered names are text only (no HTML injection); saved names sanitized and deduplicated per destination rules; no auto-open/auto-execute. |

## 6. Manual / release assurance

| Check | When | Evidence required |
| --- | --- | --- |
| Independent cryptographic/protocol review | Before any public production claim; ideally before Day 3 merge | Reviewer notes or issue link; follow-up fixes tracked |
| Cross-browser trials | Firefox and WebKit/Safari via Playwright and manual trial; mobile browsers | Results recorded in [COMPATIBILITY.md](../COMPATIBILITY.md); no "supported" claim without pass |
| Accessibility pass | Keyboard-only full flow, screen-reader labels/announcements, zoom 200%, reduced motion, contrast | Recorded checklist with browser/assistive tech versions |
| Real VM deployment verification | Before announcing a public URL | Completed [deployment checklist](../DEPLOYMENT.md#8-deployment-verification-checklist) with commit SHA |
| TURN relay path test | When credentials exist | Forced relay (host/srflx candidates blocked or `iceTransportPolicy: "relay"`), byte-identical output, coturn logs show allocation, no plaintext |
| Abuse/load test | Before public launch | Bounded memory/CPU under connection/message floods; rate limits trigger; VM stays responsive |
| Log and artifact inspection | Each release | Capture of production logs after test flow shows no content/tokens/keys; built JS contains no secrets; image scans clean |
| Incident tabletop/rotation drill | Periodically and after incidents | Documented in [RUNBOOK.md](../operations/RUNBOOK.md) |

## 7. CI gates

`.github/workflows/ci.yml` defines: web format/lint/typecheck/unit tests/build; Go gofmt/vet/race/build; Playwright
E2E; Compose + Caddy validation; three image builds with `caddy validate`; Trivy HIGH/CRITICAL fixable scans; gitleaks
with checksum-pinned binary; `npm audit --audit-level=high`; govulncheck; license policy. The first remote run
(GitHub Actions run `53013360023` on PR #1) passed all six jobs on commit `4b698fa`, recorded in
[PROJECT_STATE.md](../../PROJECT_STATE.md); local equivalents also passed on Windows Docker Desktop / Git Bash.

Future gates as features land: shared protocol fixtures, fuzz smoke, crypto vectors, two-peer byte-exact E2E,
storage-leak assertions, and TURN relay integration.
