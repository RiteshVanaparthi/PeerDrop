# PeerDrop — Security

- **Status:** Day 1 foundation. This document states what is implemented today, what is designed for later milestones, and
  what remains a known limitation. Evidence for every "implemented" claim is recorded in [PROJECT_STATE.md](../PROJECT_STATE.md).
- **Related:** [Threat model](THREAT_MODEL.md) · [Cryptography](security/CRYPTOGRAPHY.md) · [Protocol](PROTOCOL_SPEC.md) · [Privacy](PRIVACY.md) · [Operations](OPERATIONS.md)

## 1. Reporting a vulnerability

- Use GitHub's **private vulnerability reporting** (Security → Advisories → "Report a vulnerability") on
  `RiteshVanaparthi/PeerDrop`. Do not open a public issue for an unpatched vulnerability.
- Include affected component/path, version or commit, reproduction steps or proof of concept, impact, and any suggested fix.
- This is a volunteer project with no bug bounty and no guaranteed response SLA. Good-faith research that avoids privacy
  violations, data destruction, and service disruption is welcome. Do not test against infrastructure you do not own or
  have permission to test; the public deployment (when one exists) is a free-tier host — use a local Compose stack.
- Process: acknowledge → reproduce privately → fix with a regression test → publish a GitHub Security Advisory and
  credit after users can update. Reporters who want to remain anonymous will not be named.

## 2. Security model in brief

PeerDrop's security rests on four layers:

1. **Transport:** HTTPS/WSS between browsers and the edge (Caddy with automatic TLS); HTTPS-only origins in production.
2. **Control-plane minimization:** the signaling service only coordinates rooms and relays SDP/ICE. It never receives
   file bytes, manifests, keys, or the pairing secret, and its logs follow an allowlist.
3. **Application E2EE with authenticated key exchange (designed, Day 3):** ephemeral ECDH P-256, HKDF-SHA-256 salted with
   a pairing-secret-derived salt, AES-256-GCM with directional keys, deterministic nonces, header-as-AAD, confirmation
   MACs, and an explicit user-compared 16-digit safety code before any transfer metadata flows.
4. **Operational hardening:** fail-closed configuration, strict validation, least-privilege read-only containers, a
   hardened authenticated coturn relay, secret isolation, CI security gates, and honest documentation.

**Trust caveat that cannot be engineered away:** the PeerDrop origin serves the JavaScript that encrypts and decrypts
your files. A compromised origin, build pipeline, dependency, browser, or device defeats application-layer encryption.
E2EE protects against signaling/TURN/network observers, not against a malicious application origin.

## 3. Cryptographic design summary

The normative design is [security/CRYPTOGRAPHY.md](security/CRYPTOGRAPHY.md). Summary:

- **Primitives:** ECDH P-256, SHA-256, HKDF-SHA-256, HMAC-SHA-256, AES-256-GCM (128-bit tag, 96-bit nonce), Web Crypto
  CSPRNG. No custom primitives. No third-party crypto libraries.
- **Handshake:** both peers generate ephemeral non-extractable P-256 key pairs and 32-byte nonces, exchanged as
  `handshake.hello` over the DataChannel. A canonical length-prefixed transcript binds version, suite (`P256-HKDF-SHA256-AES256GCM`),
  `transferId`, roles, both public keys, and both nonces.
- **Key schedule:** `pairingSalt = SHA-256("peerdrop/v1/pairing-salt" || pairingSecret || transferId)`. HKDF-SHA-256 with
  `salt=pairingSalt`, `IKM=Z`, `info=label || transcriptHash` yields directional AES-GCM keys (`sender-to-receiver`,
  `receiver-to-sender`), directional 8-byte nonce prefixes, directional confirmation HMAC keys, and the safety-code seed.
- **Confirmation:** each side sends `HMAC-SHA-256(k_confirm_role, transcriptHash)`; verification uses constant-time
  `crypto.subtle.verify`. Mismatch aborts and drops keys.
- **Safety code:** 16 digits in four groups from rejection-sampled HMAC-SHA-256 blocks (uniform, ≈53.15 bits). Both users
  must compare it over an independent trusted channel and explicitly confirm; nothing is auto-confirmed.
- **Frames:** 52-byte header bound as AAD; nonce = 8-byte per-direction prefix || 32-bit counter; counter starts at 0,
  never resets, strict equality enforcement on receipt, fatal abort on any authentication or sequence failure; session
  terminates before counter `0xFFFFFFFF`.
- **Key/nonce lifecycle:** fresh ephemeral keys and nonces per session/DataChannel; non-extractable derived keys; no
  persistence; drop references and best-effort buffer wiping on every terminal path. JavaScript cannot guarantee physical
  zeroization.
- **Whole-file integrity scope:** per-chunk AES-GCM + exact byte counts + writer finalization for all files; additional
  whole-file SHA-256 verification for files ≤ 64 MiB. Larger files are not claimed as digest-verified.

**Current implementation state:** none of the handshake, framing, or transfer cryptography exists in Day 1. The only
related shipped code is CSPRNG token generation and canonical invitation-fragment handling
(`apps/web/src/features/pairing/invitation.ts`). The scheme has not been independently reviewed or audited.

## 4. Invitation and pairing-secret handling

- Invitation link: `https://<origin>/#/join/<transferId>.<pairingSecret>`; both tokens are 32 random bytes encoded as
  canonical 43-char base64url.
- The `pairingSecret` is generated in the browser, lives only in memory and the URL fragment, and is never sent to the
  server or persisted. The receiver strips the fragment with `history.replaceState` before any network request.
- Query parameters are never accepted as invitation material. Parsers reject non-canonical base64url (non-zero trailing bits).
- Losing the tab destroys the secret; invitations must be re-shared. Treat invite links as bearer capabilities: anyone
  with the full link can attempt to join, and an attacker with the link can MITM only if users skip safety-code comparison.

## 5. Implemented security controls (Day 1)

| Area | Control | Where |
| --- | --- | --- |
| Configuration | `PEERDROP_ENV` required (`development`/`production`); production requires explicit `SIGNALING_LISTEN_ADDR`, explicit `https://` origins, rejects `LOG_LEVEL=debug`; strict duration/integer ranges; wildcard/malformed origins rejected; startup exits code 2 on invalid config without echoing values. | `services/signaling/internal/config` + tests |
| Origin gate | `/ws` rejects missing/duplicate/malformed/unlisted `Origin` with `403 ORIGIN_NOT_ALLOWED` and any query string with `400 INVALID_REQUEST` before any upgrade; clean allowlisted origins get `501 NOT_IMPLEMENTED` because no signaling runtime exists. | `services/signaling/internal/httpserver` + tests |
| HTTP surface | Only `GET`/`HEAD` on `/healthz`, `/readyz`, `/ws`; `405` otherwise; unknown paths `404` JSON; timeouts and `MaxHeaderBytes` from validated config; security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`, `Cross-Origin-Resource-Policy`); `Cache-Control: no-store`. | `internal/httpserver`, `cmd/server` |
| Logging | Structured `slog` records with allowlisted fields only (`http.method`, fixed `http.route` label, status, response bytes, duration, immediate `client.ip`); health/readiness successes not logged; no headers, query strings, origins, bodies, or tokens logged. | `internal/httpserver`, `internal/logging` + tests |
| Graceful shutdown | SIGINT/SIGTERM → `/readyz` returns `503 not_ready` (draining) → graceful HTTP shutdown bounded by `SHUTDOWN_TIMEOUT` → force close on timeout. | `cmd/server`, `internal/httpserver` + tests |
| Edge | Caddy 2.11.9 built from source with Go 1.27.5 and patched `golang.org/x/net v0.64.0`, `klauspost/compress v1.20.2`; HSTS, CSP (`script-src 'self'`, `frame-ancestors 'none'`, `object-src 'none'`, etc.), COOP/CORP, Permissions-Policy, no `Server` header, admin API on loopback inside the container only; SPA fallback excluding `/assets/*` (404 for missing hashed assets); immutable caching for hashed assets, `no-cache` default, upstream `no-store` preserved. | `deploy/caddy/` |
| Signaling image | Multi-stage build, `CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w -buildid="`; distroless static Debian 12 nonroot runtime, UID/GID 65532, no shell; container config: read-only rootfs, `cap_drop: ALL`, `no-new-privileges`, CPU/memory/PID limits, healthcheck via `-healthcheck` mode. | `services/signaling/Dockerfile`, `deploy/compose.yaml` |
| coturn | Shared-secret auth from Docker secret file (64–128 hex chars, never logged); public IPv4 validation rejects private/documentation/loopback ranges; DNS-only realm; relay range ordered, within 49152–65535, ≤ 201 ports; `no-tls`, `no-tcp-relay`, `no-multicast-peers`, `total-quota=64`, `max-bps=5000000`; read-only rootfs, tmpfs `/tmp`, `cap_drop: ALL`, runs as `nobody` after stripping the base image's file capability; renders config into `/tmp` with `umask 077`. | `deploy/coturn/`, `deploy/compose.yaml` |
| Frontend shell | No third-party runtime requests; self-hosted fonts; strict CSP compatible build; React text rendering only (no raw HTML injection); security-model dialog explains trust boundaries; honest "Foundation preview" notice and no non-functional transfer controls; fragment parser canonical/query-rejecting and tested. | `apps/web/src/` |
| Supply chain | Exact dependency pins and lockfile; Go stdlib-only module; `.dockerignore` excludes `.env`, secrets, tests, docs; `.gitignore` excludes env/secrets/keys/build/test artifacts; CI gates: format/lint/typecheck/tests/build, Go race tests, E2E, Compose/Caddy, image builds + Trivy HIGH/CRITICAL (fixable), gitleaks, npm audit, govulncheck, license policy; Dependabot; GitHub Actions pinned to commit SHAs. | `.github/`, `scripts/`, `apps/web/package.json`, `services/signaling/go.mod` |

See [PROJECT_STATE.md](../PROJECT_STATE.md) for exact verification evidence, versions, and scan dates.

## 6. Not yet implemented (do not claim these)

- WebSocket upgrade, protocol validation, room admission, SDP/ICE relay, rate limiting, idle/absolute expiry, resume.
- Short-lived TURN credential minting from signaling (coturn is configured for it, but no issuer exists yet).
- WebRTC negotiation, DataChannel creation, E2EE handshake, safety-code confirmation UI, manifest consent, chunk
  encryption/decryption, backpressure, verification, cancellation, and cleanup of live session resources.
- Trusted-proxy handling for per-IP rate limits and logs behind Caddy.
- Account/abuse monitoring, metrics endpoint, SBOM/provenance attestations, independent audit, penetration test.

## 7. Deployment security requirements

Operators must:

1. Deploy only on a maintained Linux host with automatic security updates where possible; SSH key-only authentication;
   firewall allowing only TCP 80/443, UDP 3478, and the configured UDP relay range (default 49160–49200).
2. Create `deploy/.env` from `deploy/.env.example` with a real domain and real public IPv4; `chmod 600 deploy/.env`.
3. Create `deploy/secrets/turn_shared_secret` with `openssl rand -hex 32` under `umask 077`; never commit, paste, or log
   it. Directory `deploy/secrets` mode `0700`.
4. Keep the repository's production Compose hardening flags intact (read-only filesystems, dropped capabilities,
   non-root users, resource limits, log rotation, `no-new-privileges`).
5. Never expose signaling port 8080 publicly; never mount the Docker socket into any service.
6. Verify the [deployment checklist](DEPLOYMENT.md#8-deployment-verification-checklist) after each deploy and record the
   commit SHA.
7. Rotate secrets on suspicion of disclosure; see [OPERATIONS.md](OPERATIONS.md) and the runbook.

## 8. Security testing and assurance

- **Today:** Go unit tests for config validation, origins, HTTP methods/headers, logging privacy, health probe, and
  graceful draining; frontend unit tests for invitation parsing/canonicalization/fragment stripping, state-machine
  transitions, and capability detection; Playwright E2E for the shell with real health endpoint; local
  gitleaks/npm audit/govulncheck/Trivy runs recorded in [PROJECT_STATE.md](../PROJECT_STATE.md).
- **Planned:** known-answer crypto tests, negative frame/handshake tests, protocol fuzzing (Go `testing/fuzz`), rate-limit
  boundary tests, two-context E2E with byte comparison, tamper/replay/cancel/disconnect tests, log inspection tests, and
  pre-release independent review. The test matrix is in [SECURITY_TESTING.md](security/SECURITY_TESTING.md) and
  [PROTOCOL_SPEC.md](PROTOCOL_SPEC.md) §6, and [DATA_CHANNEL_V1.md](protocols/DATA_CHANNEL_V1.md) §9.
- **Scanning policy:** fixable HIGH/CRITICAL findings fail CI. If a finding cannot be fixed immediately, record the CVE,
  rationale, compensating control, owner, and expiry in `PROJECT_STATE.md`; do not silently suppress. No suppressions exist
  as of Day 1.

## 9. Known security gaps and accepted risks

- No runtime E2EE/transfer exists yet; the product is not usable for secure transfers today.
- Origin/build compromise defeats E2EE (inherent, disclosed).
- No anonymity; IP addresses are exposed to peers/relays and to the serving infrastructure as described in [PRIVACY.md](PRIVACY.md).
- Signaling sees the Caddy container's IP as `client.ip` in production until trusted-proxy handling is added (Day 2).
- Single-process, single-VM availability; free-tier resources are not hardened against volumetric DoS.
- No independent audit, no SBOM/signing, no penetration test.
- TURN UDP-only in v1; shared secret must be provided to signaling in Day 2 (file-based, validated at startup).

## 10. Document review

| Date | Change |
| --- | --- |
| 2026-12-31 | Initial security document for Day 1 foundation. |
