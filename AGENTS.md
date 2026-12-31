# AGENTS.md — Working in the PeerDrop Repository

This file is the standing instruction set for AI coding agents and human contributors. Read it before changing the
repository. The authoritative status of what works is [PROJECT_STATE.md](PROJECT_STATE.md); if this file, a report,
or a summary disagrees with the repository and command output, the repository and command output win.

## 1. Mission and current phase

PeerDrop is a production-oriented, privacy-first browser-to-browser file transfer tool:

- **Frontend:** React + TypeScript (strict) + Vite + Tailwind CSS in `apps/web`.
- **Signaling:** Go in `services/signaling`.
- **Data plane:** browser WebRTC `RTCPeerConnection` + ordered reliable `RTCDataChannel`.
- **Connectivity:** STUN + self-hosted coturn TURN fallback.
- **Application crypto:** Web Crypto primitives per [docs/security/CRYPTOGRAPHY.md](docs/security/CRYPTOGRAPHY.md).
- **Deployment:** Docker Compose + Caddy TLS edge on a single small Linux VM; zero-cost target with honest limits.

**Current phase: Day 1 foundation.** The repository has the frontend shell, pure invitation/state/capability modules,
Go HTTP/config/logging foundation, deployment assets, CI foundations, and docs. **Signaling sessions, WebRTC, E2EE,
and file transfer are not implemented.** Do not describe them as working. See [docs/PRD.md](docs/PRD.md) §6 for
milestones (Day 2 signaling/rooms, Day 3 encrypted data plane, Day 4 transfer engine, Day 5 hardening/deploy).

## 2. Non-negotiable rules

1. **Inspect before editing.** Check git status/branch/log, read affected files, and preserve existing uncommitted
   work, repository history, the MIT license, and useful conventions. Never run destructive git commands or
   force-push shared branches.
2. **No fake functionality.** Every visible control must work. Do not add mock transfers, simulated progress,
   placeholder success states, TODO-driven core features, or buttons that pretend unimplemented features exist. If a
   capability is not available, say so in the UI (as the current "Foundation preview" notice does) and in status.
3. **Never weaken security to pass tests.** No disabling tests, permission broadening, TLS/host verification bypass,
   wildcard production origins, permissive CORS, suppressed dependency findings without recorded rationale, or
   committing secrets. Fix regressions properly.
4. **No secrets in the repository or logs.** Never commit `.env`, real secrets, tokens, keys, certificates, or
   `deploy/secrets/`. Never log headers, query strings, raw paths, request/WS bodies, SDP/ICE, pairing secrets,
   `transferId`, resume tokens, TURN secret/credentials, filenames, sizes, keys, or file data. Update the allowlist
   docs before adding any new log field.
5. **No server-side file handling.** The signaling service must never accept, store, inspect, or log file bytes,
   manifests, keys, or pairing secrets. Do not add file upload endpoints.
6. **Truthful status.** Record PASS / FAIL / SKIPPED / NOT RUN accurately with exact commands, environment, date, and
   commit SHA. Never invent coverage, scans, CI runs, deployments, or test results. Update
   [PROJECT_STATE.md](PROJECT_STATE.md), README/docs/ADRs when behavior or configuration changes.
7. **Keep changes reviewable.** Stay within scope; avoid unrelated rewrites; keep docs and code in lockstep. Commit
   only reviewed files with meaningful messages.

## 3. Repository map

| Path | Purpose |
| --- | --- |
| `apps/web/src/app/App.tsx` | Landing shell composition; links to canonical docs |
| `apps/web/src/components/` | Presentational components + Radix security dialog |
| `apps/web/src/hooks/useServiceHealth.ts` | Same-origin `/healthz` probe (only network call today) |
| `apps/web/src/domain/sessionMachine.ts` | Pure 12-state client session transition table + tests |
| `apps/web/src/features/pairing/invitation.ts` | Pure canonical invitation fragment codec, CSPRNG, fragment strip |
| `apps/web/src/lib/browserCapabilities.ts` | Pure capability detector over an injectable environment |
| `apps/web/src/index.css` | Tailwind v4 theme tokens, component classes, motion/reduced-motion rules |
| `apps/web/tests/e2e/app.spec.ts` | Playwright Chromium shell spec against real Go server via Vite proxy |
| `services/signaling/cmd/server/` | Entry point, flags, signals, serve/shutdown, healthcheck mode |
| `services/signaling/internal/config/` | Fail-closed environment config, origin canonicalization |
| `services/signaling/internal/httpserver/` | `/healthz`, `/readyz`, `/ws` origin/query gate (403/400/501), JSON errors, middleware |
| `services/signaling/internal/logging/` | `slog` JSON (prod) / text (dev) setup |
| `services/signaling/internal/healthprobe/` | Distroless-compatible health probe client |
| `services/signaling/internal/protocolfixtures/` | Go tests verifying shared `packages/protocol/fixtures/` vectors |
| `packages/protocol/` | Shared v1 golden fixtures (signaling envelopes, tokens, close codes, crypto vectors) |
| `deploy/compose.yaml` | Production model: Caddy + signaling + coturn hardening |
| `deploy/compose.dev.yaml` | Development model: Vite + `go run` |
| `deploy/caddy/` | Caddyfile (TLS, headers/CSP, proxy, SPA fallback) + Caddy/web source Dockerfile |
| `deploy/coturn/` | Hardened coturn Dockerfile + config-rendering entrypoint |
| `deploy/.env.example` | Production Compose variables (placeholders only) |
| `scripts/` | `validate.sh`, `check-web.sh`, `check-go.sh`, `check-compose.sh`, `check-e2e.sh`, `check-dependencies.sh`, `check-licenses.mjs` |
| `.github/workflows/ci.yml` | CI gates (SHA-pinned actions); first remote run passed on PR #1 (all 6 jobs) |
| `docs/` | PRD, architecture, protocol, security, deployment, operations, ADRs, compatibility, UI |

## 4. Toolchain and commands

Pinned versions: Node `24.13.x` (`.nvmrc` = `24.13.1`), npm 11.x, Go `1.27.5`, Docker Compose v2. Scripts are POSIX
`sh`; on Windows run them with Git Bash. `make` is optional. No `.env` file is auto-loaded by the Go binary; export
variables explicitly.

```sh
# Frontend (run in apps/web)
npm ci --no-audit --no-fund
npm run format        # prettier --write .
npm run format:check
npm run lint          # eslint . --max-warnings 0
npm run typecheck     # tsc -b --pretty false
npm test              # vitest run
npm run build         # tsc -b && vite build
npx playwright install chromium
npm run test:e2e      # starts Go on 18080 + Vite on 14173 (override PEERDROP_E2E_BACKEND_PORT/APP_PORT)

# Signaling (run in services/signaling)
gofmt -w .
go vet ./...
go test ./... -count=1
CGO_ENABLED=1 go test -race ./... -count=1   # needs C compiler; CI runs on Ubuntu
go build -trimpath -ldflags="-s -w -buildid=" ./cmd/server

# Repository root (Bash)
sh scripts/validate.sh           # format/lint/typecheck/unit/build + Go + licenses + Compose/Caddy
sh scripts/validate.sh --audit   # also npm audit + govulncheck (network; install govulncheck)
sh scripts/check-e2e.sh
sh scripts/check-compose.sh      # Caddyfile needs CADDY_BIN, caddy on PATH, or Docker
sh scripts/check-licenses.mjs
docker compose --env-file deploy/.env.example -f deploy/compose.yaml config --quiet
docker compose -f deploy/compose.dev.yaml config --quiet
```

Local development servers:

```sh
# Terminal 1
cd services/signaling
PEERDROP_ENV=development ALLOWED_ORIGINS=http://localhost:5173 SIGNALING_LISTEN_ADDR=127.0.0.1:8080 go run ./cmd/server
# Terminal 2 (Vite proxies /healthz,/readyz,/api,/ws to PEERDROP_DEV_PROXY_TARGET, default 127.0.0.1:8080)
cd apps/web && npm run dev
# Or containers:
docker compose -f deploy/compose.dev.yaml up --build   # override PEERDROP_DEV_WEB_PORT/SIGNALING_PORT if busy
```

Windows host gotchas: ports 8080 and 80 may be occupied by unrelated system services — do not kill them; use
alternate ports (`PEERDROP_DEV_PROXY_TARGET`, Compose overrides, dedicated E2E ports). Docker Desktop cannot run
production coturn host networking or bind port 80 reliably; use a temp override or separate container for local
checks, never commit overrides. PowerShell/Git Bash console encoding may mangle UTF-8 em dashes in output; files are
UTF-8 — check with a Node/Python UTF-8 read if concerned.

## 5. Frontend conventions

- React 19 function components, strict TypeScript (`noUncheckedIndexedAccess`-style care is visible in existing
  code), no `any` unless unavoidable and justified. Prettier (`.prettierrc.json`), ESLint 10 flat config with
  `--max-warnings 0`, Tailwind v4 utility classes + shared classes in `index.css`.
- **Architecture:** pure domain/protocol/crypto/state code has **no React, DOM, fetch, timers, or storage imports**;
  components and hooks are thin edges. Planned module boundaries and import direction are in
  [docs/architecture/MODULE_BOUNDARIES.md](docs/architecture/MODULE_BOUNDARIES.md) — follow them when creating new
  folders. Use structural, injectable interfaces (as `browserCapabilities.ts` does) so Node/jsdom tests work without
  real WebRTC/Web Crypto.
- **Rendering safety:** render untrusted strings (filenames, messages, SDP never displayed) as text only. No
  `dangerouslySetInnerHTML`, `eval`, `new Function`, or inline event handler strings. No third-party runtime
  requests; fonts are self-hosted via `@fontsource-variable/*`.
- **Documentation links:** `App.tsx` links to canonical docs under `docs/`; `sessionMachine.ts` references
  `docs/architecture/SESSION_STATE_MACHINE.md`. Keep `SYSTEM_ARCHITECTURE.md`, `PROTOCOL_SPEC.md`, `SECURITY.md`,
  `PRIVACY.md` as canonical names (pointer files `ARCHITECTURE.md`/`PROTOCOL.md` exist for the handbook paths).
- **Truthful UI:** follow [docs/UI_DESIGN_SYSTEM.md](docs/UI_DESIGN_SYSTEM.md) §8. Keep the Foundation preview notice
  until real pairing/transfer exists; update it rather than leaving stale claims. Never show "online/ready/verified/
  complete" without the corresponding real check. Do not claim relay vs direct or whole-file digest loosely.
- **Accessibility:** semantic landmarks, labelled controls, visible focus, keyboard-operable dialogs (use Radix for
  dialogs/menus), `aria-live`/`role="status"` for async state, `prefers-reduced-motion` respected, 44px touch
  targets for primary actions. Every interactive control needs a test.
- **Secrets in client:** pairing secret, `resumeToken`, keys, transcripts, and safety-code seed stay in JS memory
  only. Never write them to storage/cookies/logs/URLs outside the initial fragment; strip the fragment with
  `stripFragmentFromHistory` before any network call. Never place secrets in `VITE_*` variables.

## 6. Go conventions

- Go 1.27.5, standard library only today. Adding a dependency requires: pinned version, license review + update to
  `scripts/check-licenses.mjs` if policy changes, `go.sum` committed, govulncheck/Trivy clean, ADR/doc mention, and
  CI update (`check-dependencies.sh` currently asserts stdlib-only and must be updated deliberately). The planned
  Day 2 WebSocket library is `github.com/coder/websocket` (ISC) — not yet in `go.mod`; do not add it until
  implementing the WS runtime.
- Config comes only from env via `config.Load(lookup)`; failures name the variable but never echo values. Use
  validated config fields; no hidden globals. Production policy is fail-closed; development defaults must never leak
  into production.
- HTTP: wrap handlers with `allowGet`, write JSON via `writeJSON` (security headers + `no-store`), add routes
  behind the existing middleware, use `http.Server` timeouts/`MaxHeaderBytes`. Do not remove `responseRecorder`'s
  `Hijack`/`Flush`/`Unwrap` before WebSocket support lands.
- Logging: use the injected `*slog.Logger` with allowlisted attributes only. Never log `r.URL`, `r.Header`,
  `r.RemoteAddr` raw (use `clientIP`), bodies, origins, or parsed tokens. Fixed route labels only. Tests must assert
  no leakage.
- Graceful shutdown: on signal mark draining, close WebSocket rooms/connections with documented codes within
  `SHUTDOWN_TIMEOUT`, then return; keep exit codes 0/1/2. Bound every queue, map, read, and timer.
- Concurrency: serialize room state (single mutex/actor), no network I/O while holding locks, inject clocks/timers
  for testability, run `go test -race` before claiming concurrency safety.
- Tests: table-driven where natural, `t.Parallel()` where safe, no sleeps for timer tests (inject clock), check
  exact error codes/status/headers and state immutability. Add regression tests for every bug fix.

## 7. Protocol and cryptography (Days 2–4)

The specifications are normative and live in [docs/PROTOCOL_SPEC.md](docs/PROTOCOL_SPEC.md),
[docs/protocols/](docs/protocols/), and [docs/security/CRYPTOGRAPHY.md](docs/security/CRYPTOGRAPHY.md). Key rules
you must not silently change:

- **Signal only through `/ws`:** JSON text, strict schema, envelope `{v:1,type,id,transferId?,payload}`; 65,536-byte
  message cap enforced before JSON decode; unknown fields/types/versions/enum values rejected; role/identity derived
  only from the connection slot; SDP/ICE relayed only between the two room members; 64 candidates max per direction.
- **Server never sees content:** no file bytes, manifest, filenames/sizes, keys, or pairing secret over signaling or
  in logs. `transferId` is 256-bit server-generated; pairing secret is 256-bit browser-generated in the URL fragment
  only; all tokens canonical 43-char base64url. Invitation format: `#/join/<transferId>.<pairingSecret>`.
- **Pairing/E2EE (Day 3):** ECDH P-256 ephemeral; canonical length-prefixed transcript bound to version, suite
  `P256-HKDF-SHA256-AES256GCM`, `transferId`, roles, public keys, nonces; `pairingSalt = SHA-256("peerdrop/v1/pairing-salt" || secret || transferId)`;
  HKDF-SHA-256 with distinct labels → directional AES-256-GCM keys, nonce prefixes, HMAC confirmation keys,
  safety-code seed; confirmation MAC over `transcriptHash`; 16-digit safety code (`peerdrop/v1/safety-code/block`
  rejection sampling); explicit user confirmation before `READY`. Do not invent ciphers, KDFs, nonces, or RNG; use
  Web Crypto and `getRandomValues`.
- **Framing (Day 3):** one binary format, 52-byte header (`version=0x01`, `frameType`, `flags=0x0000`, `seq`,
  `payloadLen`, 32-byte `transferId`, `fileIndex`, `chunkIndex`) as AAD; nonce = 8-byte directional prefix ||
  `uint32_be(seq)`; counter starts at 0 on first encrypted frame, strict equality enforcement, fatal abort on any
  AEAD/sequence/format failure, terminate before `0xFFFFFFFF`; max plaintext 64 KiB chunk / 16 KiB control.
- **Consent (Day 4):** no manifest/chunks before `READY`; no FILE_CHUNK before authenticated `manifest.accept`; a
  rejected manifest sends zero chunks; sender shows `COMPLETED` only after verified receiver `transfer.complete`.
- **Integrity claims:** per-chunk AES-GCM + exact byte counts + writer finalize for all files; whole-file SHA-256 only
  for files ≤ 64 MiB, and no "digest verified" claim above that threshold.
- **No transfer resumability in v1.** Signaling `session.resume` is transient WebSocket reattachment only.
- **Version discipline:** unknown fields/flags/types are rejected; adding fields is breaking. Any protocol/label/
  limit/crypto change requires version bump, spec + fixture + tests in the same PR, and updates to
  `docs/protocols/VERSIONING.md`. Known-answer vectors and negative tests are required before claiming crypto works.
- **No hand-rolled crypto.** Web Crypto only; non-extractable keys where possible; drop key references and
  best-effort wipe on every terminal path. Note JS cannot guarantee physical zeroization.

## 8. Deployment and CI conventions

- `deploy/compose.yaml` is the production model: keep read-only rootfs, `cap_drop: ALL`, `no-new-privileges`,
  non-root users, resource limits, bounded `json-file` logging, healthchecks, and `stop_grace_period: 15s`. Do not
  publish signaling port 8080; do not mount the Docker socket.
- Caddyfile: keep strict CSP (`script-src 'self'`, `frame-ancestors 'none'`, `object-src 'none'`; `style-src
  'unsafe-inline'` is needed for Radix inline style attributes), HSTS, COOP/CORP, Permissions-Policy, no `Server`
  header, `/assets/*` real 404, SPA fallback for other routes, and upstream `no-store` preservation. When adding
  routes, proxy only intended paths to signaling; verify headers with integration tests.
- coturn: keep `use-auth-secret` from Docker secret file, public IPv4 validation, UDP relay range within
  49152–65535 (≤ 201 ports), `no-tls`/`no-tcp-relay` until separately implemented and verified, `no-multicast-peers`,
  quotas (`total-quota=64`, `max-bps=5000000`), read-only/nobody/all-caps-dropped. The base image file capability is
  stripped in `deploy/coturn/Dockerfile`; do not remove that step. TURN TLS/TCP is not supported in v1.
- Images/base images are pinned by tag+digest; Actions by full commit SHA. Updating pins requires rebuild, Trivy scan
  (fixable HIGH/CRITICAL = 0 or documented rationale), and verification. Never bake secrets into images or pass them
  via build args. Compose secrets are file-based (`deploy/secrets/turn_shared_secret`, git-ignored; directory 0700,
  file 0600).
- `deploy/.env.example` placeholders (`peerdrop.example.invalid`, `203.0.113.10`) pass `compose config` but must fail
  at container start; do not make them pass runtime validation.
- `scripts/check-compose.sh` validates Compose + Caddyfile using `CADDY_BIN`, `caddy` on PATH, or the pinned Caddy
  image (digest pinned for reproducibility). Keep scripts POSIX `sh` and Windows Git Bash compatible.
- CI (`.github/workflows/ci.yml`) must keep least-privilege `permissions: contents: read`, SHA-pinned actions,
  gitleaks checksum verification, Trivy `ignore-unfixed: true` with HIGH/CRITICAL exit code, race-enabled Go tests,
  and the security job. Do not add paid services or secrets-dependent steps for core checks.

## 9. Documentation and reporting duties

- Keep [PROJECT_STATE.md](PROJECT_STATE.md) current after every meaningful session: date/time UTC, version, branch,
  full commit SHA, deployment state, implemented/in-progress/blocked with evidence, full verification table
  (including E2E two-peer transfer row even when NOT RUN), security review, limitations/risks, ADR links, next
  actions. After committing, update the recorded SHA (amend or follow-up commit — never cite an uncommitted hash as
  committed).
- Update relevant docs when behavior/config/limits change. Canonical docs: `docs/SYSTEM_ARCHITECTURE.md`,
  `docs/PROTOCOL_SPEC.md`, `docs/SECURITY.md`, `docs/PRIVACY.md`, `docs/THREAT_MODEL.md`, `docs/UI_DESIGN_SYSTEM.md`,
  `docs/DEPLOYMENT.md`, `docs/OPERATIONS.md`, `docs/COMPATIBILITY.md`, `docs/adr/`, `docs/architecture/`,
  `docs/security/`, `docs/protocols/`, `docs/operations/`. `docs/ARCHITECTURE.md` and `docs/PROTOCOL.md` are pointer
  files for the handbook's expected names.
- ADRs are immutable once accepted; supersede with a new numbered ADR. Update [docs/adr/README.md](docs/adr/README.md)
  index when adding one.
- Final reports to the user should follow the completion format: Completed, Verification evidence (command, result,
  commit), Security/compatibility impact, Remaining gaps, GitHub state (branch, commit, push VERIFIED/NOT PUSHED/
  FAILED, CI actual status or NOT CHECKED). Never claim push/CI success without checking.

## 10. Definition of done for a change

- [ ] Scope understood; relevant docs/specs read; existing work preserved.
- [ ] Implementation complete (no fake controls, no placeholder core logic), with tests including negative/regression
      cases.
- [ ] Formatting, lint (zero warnings), strict typecheck, unit tests, production build, Go gofmt/vet/tests (and
      `-race` for concurrency changes), E2E when UI/flow changes, Compose/Caddy checks when deploy files change.
- [ ] No secrets/payloads in code, logs, fixtures, build output, or git; `.gitignore`/`.dockerignore` respected.
- [ ] Docs/ADRs/`PROJECT_STATE.md` updated truthfully; exact commands/results recorded; new limitations listed.
- [ ] Reviewed diff; only intended files committed with a clear message; branch pushed only after fetching and
      checking divergence; remote state/CI status verified before reporting.

## 11. Useful references

- [PROJECT_STATE.md](PROJECT_STATE.md) — what actually works and verified evidence
- [docs/PRD.md](docs/PRD.md) — product requirements, milestones, acceptance evidence
- [docs/SYSTEM_ARCHITECTURE.md](docs/SYSTEM_ARCHITECTURE.md) — system design, trust boundaries, topology
- [docs/PROTOCOL_SPEC.md](docs/PROTOCOL_SPEC.md) — complete v1 wire protocol summary
- [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md) — assets, actors, threats, residual risk, review dates
- [docs/SECURITY.md](docs/SECURITY.md) — security posture, implemented vs planned, disclosure
- [docs/PRIVACY.md](docs/PRIVACY.md) — data visibility, logging allowlist, retention, browser storage
- [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) / [docs/OPERATIONS.md](docs/OPERATIONS.md) — host/deploy/run/backup
- [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) — what was actually tested per browser/platform
- [docs/UI_DESIGN_SYSTEM.md](docs/UI_DESIGN_SYSTEM.md) — tokens, components, accessibility, truthful-content rules
