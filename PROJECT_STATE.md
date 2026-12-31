# PeerDrop - Project State

Last updated: 2026-12-31 18:26 UTC
Project version: 0.1.0-unreleased (Day 1 foundation + Day 2 prerequisites)
Branch: feat/day-2-prereqs
Commit: 31b342a6112d753cf1f0cacc28c19e288308dd84 (implementation commit; status update committed separately on the same branch)
Base: b77b59a0a5e6ed867e9bbb9504dd46482e87f25c (`origin/main`, PR #1 merged; original MIT license and repository history preserved)
Deployment: not deployed (no public VM, DNS name, or TLS certificate exists; production assets validated locally only)

## Product state

- **Implemented — frontend shell (`apps/web`):** React 19.3.1 / TypeScript 5.9.3 strict / Vite 8.4.6 / Tailwind CSS
  4.3.5 landing page with a live same-origin `/healthz` badge (`cache: "no-store"`, `credentials: "omit"`, Retry on
  failure), browser readiness report for 7 capabilities (5 required, 2 optional) with "Re-run check", Radix Dialog
  security model, self-hosted Manrope/JetBrains Mono fonts, dark responsive layout, reduced-motion support, and an
  explicit "Foundation preview" notice. No fake transfer controls exist. Evidence: `npm test` (4 files, 25 tests),
  `npm run build`, Playwright Chromium shell spec.
- **Implemented — pure client modules:** canonical invitation fragment codec/validator
  (`#/join/<transferId>.<pairingSecret>`, 32-byte unpadded base64url tokens, non-canonical trailing bits rejected in
  both `parseInvitationFragment` and `buildInvitationFragment`, query-string secrets rejected, `history.replaceState`
  fragment strip, CSPRNG generation, best-effort wipe); 12-state client session transition table with terminal-state
  enforcement; injectable browser capability detector (now checking all 10 required `crypto.subtle` methods used by the
  handshake/AEAD design plus `getRandomValues`). Not yet wired to a live join/transfer route.
- **Implemented — Go 1.27.5 signaling foundation (`services/signaling`, standard library only):** fail-closed
  environment configuration (including strict ASCII-digit, no-leading-zero ports and control-char/backslash rejection
  in origins); canonical origin allowlist; `/healthz` (200 liveness JSON), `/readyz` (200 ready, 503 `not_ready` /
  `signaling: draining` during shutdown), `/ws` (origin gate → `403 ORIGIN_NOT_ALLOWED`, query-string gate → `400
  INVALID_REQUEST`, clean allowlisted origin → `501 NOT_IMPLEMENTED`, never upgrades); JSON 404/405 errors; security
  headers and `Cache-Control: no-store`; graceful SIGINT/SIGTERM shutdown bounded by `SHUTDOWN_TIMEOUT`;
  `-healthcheck=URL` probe for distroless containers; exit codes 0/1/2; structured `log/slog` JSON (production) or
  text (development) with allowlisted fields only.
- **Implemented — shared Day 2 protocol fixtures (`packages/protocol/`):** `signaling_v1.json` (limits, canonical and
  non-canonical 32/16-byte base64url tokens, error codes, RFC 6455/app close codes excluding reserved `1004`, valid
  client/server envelopes, raw invalid JSON cases including duplicate keys and forbidden `inviteSecret`) and
  `crypto_v1.json` (suite, DataChannel label, HKDF/transcript labels, limits, `SHA-256("")`, and zero-key safety-code
  vector `4347 0540 8899 7530`). Verified in Go via `services/signaling/internal/protocolfixtures/fixtures_test.go`.
- **Implemented — hardened deployment assets (`deploy/`):**
  - `deploy/compose.yaml`: production Caddy edge, private signaling service, host-networked coturn; read-only
    root filesystems, dropped capabilities, `no-new-privileges`, non-root/dedicated users, resource/PID limits, bounded
    `json-file` logging, healthchecks where applicable, `stop_grace_period: 15s`; signaling port 8080 is `expose`d only.
  - Caddy built from pinned source (`v2.11.9`, Go 1.27.5, patched `golang.org/x/net v0.64.0` and
    `github.com/klauspost/compress v1.20.2`, runtime Alpine 3.24); builds the React app and serves it with automatic
    HTTPS/ACME, strict CSP/HSTS/COOP/CORP/Permissions-Policy, `/assets/*` real 404, SPA fallback, and reverse proxy for
    `/healthz`, `/readyz`, `/api/*`, `/ws`.
  - coturn 4.19.2 hardened image: `apk upgrade`, base file capability removed, runs as `nobody` with `cap_drop: ALL`;
    entrypoint validates secret file (64–128 hex), DNS-only realm (≤253 chars, no empty or hyphen-bounded labels),
    public IPv4 (including rejecting `192.0.0.0/24` and `198.18.0.0/15`), optional private IPv4, ordered relay range
    within 49152–65535 (≤201 ports); renders `/tmp/turnserver.conf` under `umask 077` with shared-secret auth,
    `no-tls`, `no-tcp-relay`, `no-multicast-peers`, quotas (`total-quota=64`, `max-bps=5000000`). Secret is a
    git-ignored host file mounted as a Compose secret.
  - `deploy/compose.dev.yaml`: Vite + `go run` development stack with read-only source mounts, loopback ports, and
    configurable host ports (`PEERDROP_DEV_WEB_PORT`, `PEERDROP_DEV_SIGNALING_PORT`).
- **Implemented — repository gates and CI definition:** `scripts/` (`validate.sh`, `check-web.sh`, `check-go.sh`,
  `check-compose.sh`, `check-e2e.sh`, `check-dependencies.sh`, `check-licenses.mjs`), `Makefile`, SHA-pinned GitHub
  Actions, Dependabot, gitleaks checksum pinning, Trivy fixable HIGH/CRITICAL gates, license allowlist (reviewed
  build-time exceptions only: `lightningcss*` MPL-2.0, `caniuse-lite` CC-BY-4.0), Go stdlib-only assertion.
- **Implemented — documentation:** [PRD](docs/PRD.md), [system architecture](docs/SYSTEM_ARCHITECTURE.md) and
  [ARCHITECTURE pointer](docs/ARCHITECTURE.md), [protocol specification](docs/PROTOCOL_SPEC.md) and
  [PROTOCOL pointer](docs/PROTOCOL.md), [SIGNALING_V1](docs/protocols/SIGNALING_V1.md),
  [DATA_CHANNEL_V1](docs/protocols/DATA_CHANNEL_V1.md), [VERSIONING](docs/protocols/VERSIONING.md),
  [cryptography](docs/security/CRYPTOGRAPHY.md), [security testing](docs/security/SECURITY_TESTING.md),
  [threat model](docs/THREAT_MODEL.md), [security](docs/SECURITY.md), [privacy](docs/PRIVACY.md),
  [UI design system](docs/UI_DESIGN_SYSTEM.md), [compatibility](docs/COMPATIBILITY.md),
  [deployment](docs/DEPLOYMENT.md), [operations](docs/OPERATIONS.md) plus
  [observability](docs/operations/OBSERVABILITY.md), [runbook](docs/operations/RUNBOOK.md),
  [backup & recovery](docs/operations/BACKUP_AND_RECOVERY.md), seven ADRs in [docs/adr](docs/adr/README.md),
  architecture notes ([session state machine](docs/architecture/SESSION_STATE_MACHINE.md),
  [module boundaries](docs/architecture/MODULE_BOUNDARIES.md),
  [trust boundaries](docs/architecture/TRUST_BOUNDARIES.md)), [README](README.md), and [AGENTS.md](AGENTS.md).
- **In progress — Day 2 signaling runtime:** WebSocket upgrade, strict message validation, in-memory rooms, join/
  resume/leave, SDP/ICE relay, rate limits, trusted-proxy client identity, TURN REST credential minting, expiry tests.
- **In progress — Days 3–4 runtime:** WebRTC negotiation, DataChannel framing, ECDH P-256/HKDF-SHA-256/AES-256-GCM
  handshake, safety-code confirmation UI, manifest consent, chunk streaming with backpressure, progressive writes,
  integrity checks, cancellation and cleanup. Design complete; **no code exists for these yet**.
- **Blocked / not verified on this host:** the unchanged production Compose stack cannot run faithfully on this Windows
  Docker Desktop host because TCP port 80 is already bound by Windows HTTP.sys (PID 4) and `network_mode: host` for
  coturn cannot reproduce a Linux VM's host networking/relay path. Images, signaling runtime, and local edge/TURN
  behavior were verified individually and/or with temporary uncommitted overrides. A real Linux VM with public DNS,
  firewall, and UDP relay range is required for final deployment verification ([DEPLOYMENT.md](docs/DEPLOYMENT.md#8-deployment-verification-checklist)).
- **Not implemented:** WebSocket/session runtime, TURN credential issuer, WebRTC client, application E2EE, safety-code
  UI, transfer engine, real two-peer transfer, Firefox/WebKit/mobile support, metrics/alerting, backups automation,
  public deployment, SBOM/provenance/signing, independent security audit.

## Verification

All commands below were run locally for this Day 1 implementation. Environment unless noted: Windows 11 Home
10.0.26300 x64, Git Bash 5.3.15, Node 24.13.1, npm 11.8.0, Go 1.27.5 windows/amd64, Docker 29.7.2 (Docker Desktop,
`linux/amd64` containers), Docker Compose v5.5.1, local Caddy v2.10.2, Trivy 0.77.0 (DB updated 2026-12-31 07:08 UTC),
gitleaks 8.30.1, govulncheck v1.11.0 (DB updated 2026-12-16 21:59 UTC), Playwright 1.66.1 Chromium. Exact commands were
prefixed with `export PATH="/c/Users/rithv/AppData/Local/Temp/opencode/tools/go/bin:/c/Users/rithv/go/bin:$PATH"` and
`CADDY_BIN="/c/Users/rithv/AppData/Local/Temp/opencode/tools/caddy/caddy.exe"` where needed.

| Command / test | Result | Environment | Notes |
|---|---|---|---|
| `npm run format:check` (in `apps/web`) | PASS | Windows, Node 24.13.1 | `prettier --check .` — all matched files formatted. Run inside `sh scripts/validate.sh --audit`. |
| `npm run lint` (in `apps/web`) | PASS | Windows, Node 24.13.1 | `eslint . --max-warnings 0`, zero warnings/errors. Run inside validation. |
| `npm run typecheck` (in `apps/web`) | PASS | Windows, Node 24.13.1 | `tsc -b --pretty false`, strict project references. Run inside validation. |
| `npm test` (in `apps/web`) | PASS | Windows, Node 24.13.1 | Vitest 5.1.2: 4 test files, 25 tests passed (`App`, invitation, session machine, browser capabilities). Run inside validation. |
| `npm run build` (in `apps/web`) | PASS | Windows, Node 24.13.1 | Vite 8.4.6: 2328 modules; `dist/index.html` 0.77 kB (gzip 0.44), `assets/index-D5hIkYsI.js` 307.73 kB (gzip 97.29), `assets/index-gy3K1CEZ.css` 36.70 kB (gzip 11.95). Run inside validation. |
| `gofmt -l .`; `go vet ./...`; `go test ./... -count=1`; `go build -trimpath -ldflags="-s -w -buildid=" ./cmd/server` | PASS | Windows, Go 1.27.5 | `sh scripts/check-go.sh` inside validation: no unformatted files, vet clean, all 6 packages passed (`cmd/server`, `internal/config`, `internal/healthprobe`, `internal/httpserver`, `internal/logging`, `internal/protocolfixtures`), stripped build succeeded. |
| `CGO_ENABLED=1 go test -race ./... -count=1` | PASS | Docker `golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e`, source mounted read-only | Native Windows `-race` requires gcc, which this host lacks (`cgo: C compiler "gcc" not found`); race run executed in the pinned Linux Go container (2026-12-31 18:24 UTC). All 6 packages passed incl. `internal/protocolfixtures`. |
| `sh scripts/validate.sh --audit` (root) | PASS | Git Bash / Windows 11, tools above | Latest run (2026-12-31 18:25 UTC) on `feat/day-2-prereqs`: Prettier, ESLint `--max-warnings 0`, `tsc -b`, Vitest (4 files, 25 tests), Vite build (`dist/assets/index-D5hIkYsI.js` 307.73 kB / gzip 97.29 kB), `gofmt`, `go vet`, `go test ./... -count=1` (all 6 packages incl. `internal/protocolfixtures`), trimmed Go build, license policy (318 npm packages, Go stdlib only), Compose/Caddy validation, `npm audit --audit-level=high` (`found 0 vulnerabilities`), `govulncheck ./...` (`No vulnerabilities found.`). Exit 0. |
| `node scripts/check-licenses.mjs` | PASS | Windows, Node 24.13.1 | 318 resolved npm packages; only reviewed exceptions `caniuse-lite` (CC-BY-4.0) and `lightningcss*` (MPL-2.0, build-time); Go signaling module: 0 third-party modules. Run inside validation. |
| `sh scripts/check-compose.sh` | PASS | Git Bash; Compose v5.5.1; local Caddy 2.10.2 | `deploy/compose.yaml` validates with `deploy/.env.example`, `deploy/compose.dev.yaml` validates, `deploy/caddy/Caddyfile` validates. Run inside validation. |
| `sh scripts/check-e2e.sh` | PASS | Windows, Node 24.13.1, Go 1.27.5, Playwright Chromium 1.66.1 | Latest run (2026-12-31 18:25 UTC): 1 Chromium test passed (`tests/e2e/app.spec.ts`) in 9.2s against real Go server on `127.0.0.1:18080` via Vite proxy. |
| `docker build` + Trivy image scans (`peerdrop-signaling:local`, `peerdrop-coturn:local`) | PASS | Docker 29.7.2, Trivy 0.77.0 | Latest run (2026-12-31 18:25 UTC): both rebuilt images exited 0 with `0` fixable HIGH/CRITICAL vulnerabilities (Debian 12.15, Go binary, Alpine 3.24.4). Caddy image was not rebuilt (unchanged since PR #1). |
| `gitleaks dir . --no-banner --redact --exit-code 1` | PASS | gitleaks 8.30.1, Windows | Latest run (2026-12-31 18:24 UTC): `935.08 KB` scanned, `no leaks found` (after replacing a synthetic base64 credential string in `signaling_v1.json` that tripped `generic-api-key` with a zero-entropy 20-byte base64 fixture). History scan through `8a03d43`: no leaks found (earlier run). |
| coturn entrypoint negative validation (IP & realm checks) | PASS | Git Bash, Windows | Verified `192.0.0.1`, `198.18.0.1`, `198.19.255.1`, `203.0.113.10`, `bad..realm`, `-bad.example`, `bad-.example`, `bad.-example.test`, `bad-.example.test`, and a 254-char realm are all rejected with exit 1. |
| GitHub Actions CI (`.github/workflows/ci.yml`), run `53013360023` on commit `4b698fa` | PASS | `ubuntu-latest` runners, trigger `pull_request` (PR #1, now merged at `b77b59a`) | All 6 jobs succeeded prior to `feat/day-2-prereqs`; run CI on the new branch PR after pushing. Run: https://github.com/RiteshVanaparthi/PeerDrop/actions/runs/53013360023 |
| E2E two-peer transfer (byte-identical browser-to-browser file transfer) | NOT RUN | — | Not implemented (Days 2–4); no transfer path exists to test. Must not be claimed. |
| Signaling container runtime smoke test (`docker run` production env, read-only, `cap_drop: ALL`, `no-new-privileges`, port 18181/18182) | PASS | Docker 29.7.2, `peerdrop-signaling:local`, UID/GID 65532:65532 | Earlier Day 1 run: `/healthz` 200 expected JSON; `/readyz` 200 ready JSON; `/ws` missing Origin 403, allowed Origin 501, denied Origin 403; `POST /healthz` 405 + error JSON; headers present; `/server -healthcheck=...` exit 0; SIGTERM graceful exit 0; allowlisted JSON logs verified. |
| Caddy + signaling + coturn integration (local production images with temporary uncommitted port/coturn overrides) | PASS | Docker Desktop 29.7.2, local test certificate (`curl -k`) | Earlier Day 1 run: `/` 200 HTML, `/assets` existing 200 and missing 404, SPA fallback 200, `/healthz` 200, `/readyz` 200, `/ws` 403/501 behavior, POST `/healthz` 405, security headers verified, missing `Server` header. Not a real ACME/Linux host deployment. |
| coturn runtime config and negative validation (container runs, rendered `/tmp/turnserver.conf`, invalid inputs) | PASS | Docker 29.7.2, `peerdrop-coturn:local`/hardened image, temporary test secret | Earlier Day 1 run: entrypoint rejects invalid secrets/IPs/realms/ranges; valid input runs `turnserver` as `nobody` (65534) with read-only rootfs, tmpfs `/tmp`, `cap_drop: ALL`; rendered config uses shared-secret auth, `no-tls`, `no-tcp-relay`, quotas, relay range. No authenticated relay session yet. |
| Public deployment, real ACME certificate, external port scan, backup/restore drill, load/abuse test, independent crypto/security audit | NOT RUN | — | No Linux VM/public domain exists; runtime features and audit prerequisites do not exist yet. |

## Security review

- **Threat model:** authored 2026-12-31 in [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md) covering assets, actors, trust
  assumptions, threats T-01…T-18, implemented vs planned controls, residual risks, and review triggers. It explicitly
  separates Day 1 active controls from design-target mitigations. No independent review has occurred.
- **Peer verification:** designed in [docs/PROTOCOL_SPEC.md](docs/PROTOCOL_SPEC.md),
  [docs/security/CRYPTOGRAPHY.md](docs/security/CRYPTOGRAPHY.md), and ADR 0005 (ECDH P-256, pairing-secret-derived
  HKDF salt, directional AES-256-GCM keys, confirmation HMACs, 16-digit safety code, explicit confirmation), with a
  worked safety-code example. **Not implemented**; seed vectors (`SHA-256("")` and the zero-key safety-code vector) are
  now in `packages/protocol/fixtures/` and verified in Go, but no ECDH/HKDF/handshake implementation, negative
  handshake tests, or UI exist yet. No peer-verification claim is made.
- **Key/nonce handling:** designed only (52-byte AAD header, directional 96-bit nonce = 8-byte prefix + 32-bit counter,
  strict sequence equality, abort before `0xFFFFFFFF`, memory-only secrets, best-effort wiping, no persistence). Only
  the CSPRNG invitation-secret and fragment-stripping helpers are implemented and unit-tested.
- **Dependency / container scan:** 2026-12-31 — `npm audit --audit-level=high`: 0 vulnerabilities; govulncheck v1.11.0:
  no vulnerabilities; gitleaks 8.30.1 working-tree scan: no leaks; Trivy 0.77.0 fixable HIGH/CRITICAL on all three
  local images: 0; license policy: PASS with only reviewed build-time exceptions. Go module has zero third-party
  dependencies. No findings were suppressed; no SBOM/provenance generated yet. GitHub Actions run `53013360023` also passed its gitleaks history scan, npm audit, govulncheck, license policy, container builds, and Trivy image scans on Ubuntu.
- **Implemented controls verified:** fail-closed config validation and origin canonicalization; `/ws` fail-closed
  origin gate (403) and query-string gate (400); privacy-safe logging; health/readiness/graceful draining; hardened
  images/Compose definitions; Caddy CSP/header/trailing 404 behavior locally; coturn shared-secret config and negative
  validation; invitation canonicalization and query-secret rejection; CSPRNG-only token helper.
- **Known security gaps:** no signaling/E2EE/transfer runtime; no rate limiting yet; production signaling sees Caddy's
  container IP as `client.ip` (no trusted-proxy handling yet); TURN secret is not yet mounted into signaling and no
  short-lived TURN credentials are minted; TURN is UDP-only (`no-tls`, `no-tcp-relay`); whole-origin compromise defeats
  E2EE (disclosed); IP addresses are exposed to peers/relays (not anonymous); no independent audit, penetration test,
  SBOM, or artifact signing; no real deployment/port scan/log review under live traffic yet.

## Known limitations and risks

- **No usable transfer yet:** users cannot pair or send files; the UI states "Foundation preview" and `/ws` returns
  `501 NOT_IMPLEMENTED` for allowed origins. Any claim of working P2P transfer would be false.
- **Windows host cannot reproduce production network topology:** port 80 conflict and Docker Desktop host networking
  limits; local integrations used uncommitted temporary overrides and test certificates. Real Linux VM deployment,
  ACME issuance, firewall/port scan, and TURN relay path remain unverified ([DEPLOYMENT.md](docs/DEPLOYMENT.md)).
- **Zero-cost target is not guaranteed:** free-tier eligibility, egress quotas, idle reclamation, and dynamic DNS
  continuity are outside repository control; TURN relay traffic can dominate egress. No uptime SLA; single VM, single
  signaling process, in-memory rooms; restart drops sessions; no transfer resumability.
- **Trust and privacy limits:** the serving origin and its build pipeline can read plaintext and pairing secrets if
  compromised; WebRTC exposes IP addresses to peers/relays; signaling/TURN/host observe metadata; `client.ip` logging
  is not yet proxy-aware. No anonymity.
- **Browser support evidence is narrow:** only Playwright Chromium exercised the shell; Firefox, WebKit/Safari, Edge,
  and mobile are untested and not claimed supported. Capability detection checks API presence only (does not yet
  verify every Web Crypto method or real DataChannel/storage behavior).
- **Operational gaps:** no metrics/tracing/alerting, no automated backups or restore drill, no coturn Compose
  healthcheck, no log shipping, no rate limiting, no public deployment. CI gates passed in GitHub Actions run
  `53013360023` (all 6 jobs); see PR #1's latest run for follow-up status commits.
- **CI/build scope:** images built and scanned locally on `linux/amd64` only; arm64 builds not exercised. Caddy is
  built from pinned source with patched modules during Day 1; base images (`node`, `go`, `alpine`, `distroless`,
  `coturn`) and Actions need regular updates/rebuilds and Dependabot review. As of 2026-12-31, four Dependabot branches
  exist on `origin` (not yet reviewed/merged): `alpine-3.25`, `node-26.15.1-bookworm-slim`, `jsdom-31.3.0`, and
  `types/node-26.6.12`.
- **Day 2 dependency pre-check (not yet added to `go.mod`):** `github.com/coder/websocket` (formerly `nhooyr/websocket`)
  checked 2026-12-31 — **ISC License**, actively maintained, latest release `v1.8.17` on pkg.go.dev. Keep `go.mod`
  stdlib-only until Day 2 implements `/ws`, then pin `v1.8.17`, commit `go.sum`, and deliberately update
  `scripts/check-licenses.mjs` and `scripts/check-dependencies.sh`.
- **Design-only crypto/protocol:** the safety-code worked example in the docs is an algorithm check, not a security
  recommendation or test-vector suite; full known-answer and negative tests are mandatory before implementing or
  claiming cryptographic security.

## Decisions / ADRs

- [ADR 0001](docs/adr/0001-go-signaling-service.md) — Go 1.27.5 stdlib-first signaling service with a minimal HTTP
  surface (Day 1 slice implemented; WebSocket runtime Day 2).
- [ADR 0002](docs/adr/0002-browser-webrtc-data-channel.md) — browser WebRTC `RTCPeerConnection` + one ordered, reliable
  `RTCDataChannel` as the data plane with application E2EE on top (design only).
- [ADR 0003](docs/adr/0003-in-memory-ephemeral-sessions.md) — in-memory ephemeral sessions, hashed resume tokens,
  no persistence; restart loses rooms (design only).
- [ADR 0004](docs/adr/0004-self-hosted-coturn.md) — self-hosted coturn with file-based shared-secret auth, restricted
  UDP relay range/quotas, TLS/TCP disabled until verified (image/entrypoint implemented; credential minting Day 2).
- [ADR 0005](docs/adr/0005-pairing-e2ee-protocol.md) — fragment pairing secret, ECDH/HKDF/AES-GCM handshake,
  confirmation MACs, 16-digit safety code, consent and framing (design only).
- [ADR 0006](docs/adr/0006-browser-storage-and-secrets.md) — memory-only secrets; IndexedDB/OPFS only for non-secret
  local bookkeeping/staging (design only beyond invitation helpers).
- [ADR 0007](docs/adr/0007-zero-cost-single-vm-deployment.md) — single free-tier Linux VM running Compose, Caddy edge,
  distroless signaling, host-networked coturn; no zero-cost or uptime guarantee (assets implemented, not deployed).
- Index: [docs/adr/README.md](docs/adr/README.md).

## Next concrete actions

1. **Day 2 — signaling runtime:** add pinned `github.com/coder/websocket@v1.8.17` (ISC, verified 2026-12-31; update
   `go.sum`, `scripts/check-licenses.mjs`, and `scripts/check-dependencies.sh` deliberately), wire strict JSON/message
   decoding directly against `packages/protocol/fixtures/signaling_v1.json` under the 64 KiB pre-decode cap,
   in-memory room store with expiry/30 s reconnect grace (never replacing live slots) using injected clocks,
   sender/receiver authorization, SDP/ICE relay, rate limits, trusted-proxy configuration, TURN REST credential minter
   reading the secret file into signaling, drain/close handling (using valid close codes only — never `1004`), and
   negative/protocol/fuzz/race tests.
2. **Day 3 — encrypted data plane:** implement and test invitation join route, WebRTC negotiation, DataChannel framing,
   ECDH/HKDF/AES-GCM handshake with known-answer vectors, safety-code UI/logic, confirmation MACs, and manifest
   consent; run in two isolated browser contexts.
3. **Day 4 — transfer engine:** chunk streaming with `bufferedAmount` backpressure, progressive destination writers
   (File System Access / OPFS / bounded Blob fallback), per-file/per-transfer verification, cancellation/disconnect/
   cleanup, byte-identical two-peer E2E tests including multi-file and slow-receiver cases.
4. **Day 5 — hardening and deployment:** Firefox/WebKit trials, accessibility pass, load/abuse testing, independent
   crypto review, real Linux VM + DNS + ACME deployment using the [deployment verification checklist](docs/DEPLOYMENT.md#8-deployment-verification-checklist),
   backup/restore drill, CI verification, and update this status file with evidence (including any remaining gaps).
5. **Before public launch:** add SBOM/provenance/signing, metrics/alerting plan, real port scan/TLS checks, log
   inspection under test traffic, and re-review threat model/privacy docs after runtime lands.
