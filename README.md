# PeerDrop

**Private, browser-to-browser file transfer.** PeerDrop is a privacy-first peer-to-peer file-transfer
application: a sender creates a temporary session, shares an invitation link with one receiver, and the two
browsers move encrypted file chunks directly over WebRTC — through a self-hosted TURN relay only when the network
requires it. The Go signaling server coordinates setup and never receives file contents, manifests, keys, or the
pairing secret.

> **Current status: Day 1 foundation preview.** This repository contains an honest, tested foundation:
> a React 19 landing shell with live service health and browser-readiness checks, pure TypeScript modules for
> invitations, session transitions and capability detection, a Go signaling HTTP/config/logging foundation, hardened
> Caddy/coturn/signaling images, Compose models, CI workflow, and complete architecture/protocol/security/operations
> documentation. **Signaling sessions, WebRTC negotiation, E2EE handshake, and file transfer are not implemented
> yet** (planned Days 2–4). The app says so in the UI, and `/ws` returns `501 NOT_IMPLEMENTED` after the origin
> check. See [PROJECT_STATE.md](PROJECT_STATE.md) for exact evidence and [PRD.md](docs/PRD.md) for the milestone plan.

No public deployment exists. Instructions for deploying on a single free-tier Linux VM are in
[DEPLOYMENT.md](docs/DEPLOYMENT.md); they have not been executed on a real VM.

## What exists today (Day 1)

- **Frontend shell** (`apps/web`, React 19.3, TypeScript 5.9 strict, Vite 8.4, Tailwind CSS 4.3):
  - Dark, responsive landing page explaining the trust model, protocol primitives, and honest limitations.
  - Real service-health badge driven by same-origin `GET /healthz` (`cache: "no-store"`, `credentials: "omit"`)
    with retry and offline state.
  - Local browser capability report (5 required, 2 optional capabilities) with "Re-run check".
  - Accessible Radix Dialog for the security model (focus trap, Escape/overlay close, labelled description).
  - No fake transfer buttons or placeholder success indicators.
- **Pure client modules with tests:**
  - Canonical invitation fragment codec (`#/join/<transferId>.<pairingSecret>`): 256-bit base64url tokens, rejection
    of non-canonical encodings and query-string secrets, fragment stripping via `history.replaceState`, CSPRNG
    generation, best-effort buffer wipe.
  - 12-state session transition table with terminal-state enforcement.
  - Browser capability detector over an injectable environment.
- **Go 1.27.5 signaling foundation** (`services/signaling`, standard library only):
  - Fail-closed environment configuration (`development` / `production`), strict duration/integer bounds, explicit
    origin allowlist, origin canonicalization, HTTPS-only production origins, no `debug` logging in production.
  - `GET`/`HEAD` `/healthz` (liveness), `/readyz` (readiness, `503` while draining), `/ws` (origin allowlist gate →
    `403`, query-string gate → `400 INVALID_REQUEST`, clean allowlisted origin → `501 NOT_IMPLEMENTED`), JSON `404`/`405`,
    security headers, `Cache-Control: no-store`.
  - Graceful SIGINT/SIGTERM shutdown bounded by `SHUTDOWN_TIMEOUT`; `-healthcheck=URL` probe mode for distroless
    containers; exit codes `0` OK, `1` runtime, `2` configuration.
  - Structured `log/slog` logs (JSON in production) with an allowlist of fields; no headers, query strings, raw
    paths, bodies, or secrets.
- **Hardened deployment assets** (`deploy/`):
  - Production Compose model: Caddy edge (TLS/ACME, static build, CSP/security headers, reverse proxy), distroless
    non-root signaling (read-only, all caps dropped), host-networked coturn (read-only, `nobody`, all caps dropped,
    shared-secret auth from a Docker secret file, restricted UDP relay range, quotas). Resource limits and bounded
    JSON log rotation on every service.
  - Caddy built from pinned 2.11.9 source with Go 1.27.5 and patched modules; all base images pinned by digest.
  - Development Compose model (Vite + `go run`, read-only source mounts, loopback-only ports, configurable host
    ports for 8080 conflicts).
- **Verification & CI foundations:**
  - POSIX check scripts (`scripts/`), optional `Makefile`, and `.github/workflows/ci.yml` (web, Go race tests,
    Chromium E2E, Compose/Caddy validation, image builds + Trivy fixable HIGH/CRITICAL scan, gitleaks, npm audit,
    govulncheck, license policy) with SHA-pinned Actions and Dependabot.
- **Documentation:** architecture, protocol, threat model, security, privacy, UI design system, compatibility,
  deployment, operations, seven ADRs, `AGENTS.md`, and [PROJECT_STATE.md](PROJECT_STATE.md).

## What does not exist yet

- No WebSocket upgrade, rooms, presence, SDP/ICE relay, rate limiting, resume, or TURN credential minting
  (Day 2).
- No WebRTC peer connection, DataChannel framing, ECDH/HKDF/AES-GCM handshake, safety-code confirmation UI, or
  manifest consent (Day 3).
- No chunk streaming, backpressure, verification, cancellation, or cleanup of live transfer resources (Day 4).
- No Firefox/Safari/mobile validation, no accessibility audit tooling, no real deployment or relay test (Day 5).
- No accounts, server-side file storage, analytics, cookies, or third-party runtime requests — by design.

## Supported browsers

Only the Day 1 shell has been exercised, in **Playwright Chromium 1.66.1**. Google Chrome/Edge share the engine but
are not separately verified; **Firefox, Safari/WebKit, and mobile browsers are untested and not claimed supported**.
The future runtime requires a secure context, WebRTC DataChannel, Web Crypto, IndexedDB, and File/Blob/ArrayBuffer;
OPFS and File System Access are optional. See [COMPATIBILITY.md](docs/COMPATIBILITY.md) for the full matrix and
known detector gaps.

## Quick start (local development)

Prerequisites:

- Node.js 24.13.x and npm 11.x (`apps/web/.nvmrc` pins `24.13.1`).
- Go 1.27.5 on `PATH` (module `go 1.27.5`, stdlib only).
- For containers: Docker Engine/Desktop with Compose v2; for E2E: `cd apps/web && npx playwright install chromium`.

### Option A — run Vite and Go directly

Terminal 1 (signaling):

```sh
cd services/signaling
PEERDROP_ENV=development \
ALLOWED_ORIGINS=http://localhost:5173 \
SIGNALING_LISTEN_ADDR=127.0.0.1:8080 \
go run ./cmd/server
```

PowerShell equivalent (set each variable first):

```powershell
$env:PEERDROP_ENV = 'development'
$env:ALLOWED_ORIGINS = 'http://localhost:5173'
$env:SIGNALING_LISTEN_ADDR = '127.0.0.1:8080'
cd services/signaling; go run ./cmd/server
```

Terminal 2 (frontend):

```sh
cd apps/web
npm ci
npm run dev
```

Open <http://localhost:5173>. Vite proxies `/healthz`, `/readyz`, `/api`, and `/ws` to `http://127.0.0.1:8080` by
default; set `PEERDROP_DEV_PROXY_TARGET` (for example `http://127.0.0.1:18081`) if port 8080 is busy. The production
app uses same-origin paths; no API base URL is compiled into the bundle.

### Option B — Docker development stack

```sh
docker compose -f deploy/compose.dev.yaml up --build
```

Open <http://localhost:5173>. If host ports are occupied, override
`PEERDROP_DEV_WEB_PORT` / `PEERDROP_DEV_SIGNALING_PORT` (defaults `5173` / `8080`). Source trees are mounted read-only.
This file is for development only; see [DEPLOYMENT.md](docs/DEPLOYMENT.md) for production.

### Useful endpoints

```sh
curl -i http://127.0.0.1:8080/healthz   # 200 {"status":"ok","service":"peerdrop-signaling"}
curl -i http://127.0.0.1:8080/readyz    # 200 ready, 503 not_ready while draining
curl -i -H 'Origin: http://localhost:5173' http://127.0.0.1:8080/ws  # 501 after origin gate
curl -i -H 'Origin: https://evil.example' http://127.0.0.1:8080/ws  # 403 ORIGIN_NOT_ALLOWED
```

## Configuration

The Go service reads configuration **only from environment variables**; no `.env` file is loaded implicitly.
[`.env.example`](.env.example) documents local development values. `deploy/.env.example` documents the production
Compose variables (domain, public IP, TURN realm, port range, optional timeouts); `deploy/secrets/turn_shared_secret`
is a git-ignored file-based secret created on the deployment host.

| Variable | Required | Default | Notes |
| --- | --- | --- | --- |
| `PEERDROP_ENV` | Yes | — | `development` or `production`; never defaulted. |
| `ALLOWED_ORIGINS` | Yes | — | Comma-separated exact origins, max 16, no wildcard/path/query/fragment/credentials. Production requires `https://`. |
| `SIGNALING_LISTEN_ADDR` | Production; optional dev | `127.0.0.1:8080` (dev) | `host:port`; Compose uses `0.0.0.0:8080` on the private network. |
| `LOG_LEVEL` | No | `info` | `debug` (development only), `info`, `warn`, `error`. |
| `HTTP_READ_HEADER_TIMEOUT` | No | `5s` | 1–30 s, must not exceed `HTTP_READ_TIMEOUT`. |
| `HTTP_READ_TIMEOUT` | No | `15s` | 1 s–2 min. |
| `HTTP_WRITE_TIMEOUT` | No | `30s` | 1 s–2 min. |
| `HTTP_IDLE_TIMEOUT` | No | `60s` | 5 s–10 min. |
| `SHUTDOWN_TIMEOUT` | No | `10s` | 1 s–2 min; Compose waits 15 s before SIGKILL. |
| `MAX_HEADER_BYTES` | No | `16384` | 4096–65536. |

Frontend build-time variable: `PEERDROP_DEV_PROXY_TARGET` (Vite dev/preview proxy target only, default
`http://127.0.0.1:8080`). No secrets or production environment variables are compiled into the browser bundle.

Production Compose variables (`deploy/.env`): `PEERDROP_DOMAIN`, `TURN_EXTERNAL_IP`, `TURN_REALM` (required),
`TURN_PRIVATE_IP`, `TURN_MIN_PORT`/`TURN_MAX_PORT` (optional, defaults `49160`–`49200`), plus optional signaling
overrides. Details and validation rules: [DEPLOYMENT.md](docs/DEPLOYMENT.md#4-configuration-variables).

## Tests and quality gates

From `apps/web`:

```sh
npm run format:check   # Prettier
npm run lint           # ESLint, zero warnings allowed
npm run typecheck      # tsc -b strict
npm test               # Vitest (4 files, 25 tests at Day 1)
npm run build          # production bundle to dist/
npm run test:e2e       # Playwright Chromium, starts real Go server + Vite on 18080/14173
```

From `services/signaling`:

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
CGO_ENABLED=1 go test -race ./... -count=1   # requires a C compiler; verified locally in the Linux Go container
go build -trimpath -ldflags="-s -w -buildid=" ./cmd/server
```

Repository-level scripts (POSIX `sh`; on Windows run via Git Bash):

```sh
sh scripts/validate.sh           # web checks, Go checks, licenses, Compose/Caddy validation
sh scripts/validate.sh --audit   # adds npm audit + govulncheck (network; govulncheck must be installed)
sh scripts/check-e2e.sh          # Playwright shell spec
sh scripts/check-dependencies.sh # npm audit, Go stdlib-only assertion, govulncheck
node scripts/check-licenses.mjs  # dependency license allowlist + Go stdlib-only check
sh scripts/check-compose.sh      # Compose config (prod + dev) and Caddyfile validation
```

`make` targets mirror these for environments with GNU make (`make help`). CI (`.github/workflows/ci.yml`) runs the
same gates plus image builds and Trivy scans. The first remote run (PR #1, run 53013360023) passed all six jobs on
commit `4b698fa`. Exact local commands, environment and results are recorded in [PROJECT_STATE.md](PROJECT_STATE.md).

## Deployment

The reference deployment targets one small Linux VM running Docker Compose with Caddy (automatic HTTPS), the
signaling container, and host-networked coturn. Start with [DEPLOYMENT.md](docs/DEPLOYMENT.md) and use the
[verification checklist](docs/DEPLOYMENT.md#8-deployment-verification-checklist). The zero-cost target depends on
free-tier eligibility, quotas, egress allowances, and DNS availability outside this repository's control; there is
no uptime SLA and no paid service is included. No public URL is live today.

Operations, logging, abuse response, backups and recovery are covered in [OPERATIONS.md](docs/OPERATIONS.md) and
[docs/operations/](docs/operations/).

## Security and privacy

- No cookies, accounts, analytics, third-party runtime assets, or server-side file storage.
- Invitation pairing secret lives in the URL fragment and memory only; stripped from history before networking;
  never sent to the server or persisted.
- Designed E2EE: ephemeral ECDH P-256 + pairing-salt HKDF-SHA-256 + directional AES-256-GCM keys, deterministic
  nonces with strict 32-bit counters, header as AAD, HMAC confirmation, 16-digit user-compared safety code, consent
  before chunks. **Designed and documented only — not implemented in Day 1 and not independently audited.**
- Hardened containers, strict CSP, origin allowlist, privacy-safe allowlisted logs, pinned dependencies and
  digests, security scans.
- Trust caveat: the PeerDrop origin serves the JavaScript that encrypts/decrypts files; a compromised origin,
  dependency, build pipeline, browser, or device defeats application-layer encryption. WebRTC can expose IP
  addresses to peers/relays; PeerDrop is not anonymous. Free-tier infrastructure is constrained.
- Report vulnerabilities via GitHub private vulnerability reporting on
  [`RiteshVanaparthi/PeerDrop`](https://github.com/RiteshVanaparthi/PeerDrop) — see [SECURITY.md](docs/SECURITY.md).

## Documentation map

| Area | Documents |
| --- | --- |
| Product & status | [PRD](docs/PRD.md) · [PROJECT_STATE](PROJECT_STATE.md) · [Compatibility](docs/COMPATIBILITY.md) · [UI design system](docs/UI_DESIGN_SYSTEM.md) |
| Architecture | [System architecture](docs/SYSTEM_ARCHITECTURE.md) (also [ARCHITECTURE.md](docs/ARCHITECTURE.md)) · [Session state machine](docs/architecture/SESSION_STATE_MACHINE.md) · [Module boundaries](docs/architecture/MODULE_BOUNDARIES.md) · [Trust boundaries](docs/architecture/TRUST_BOUNDARIES.md) · [ADRs](docs/adr/) |
| Protocol | [PROTOCOL_SPEC.md](docs/PROTOCOL_SPEC.md) (also [PROTOCOL.md](docs/PROTOCOL.md)) · [Signaling v1](docs/protocols/SIGNALING_V1.md) · [DataChannel v1](docs/protocols/DATA_CHANNEL_V1.md) · [Versioning](docs/protocols/VERSIONING.md) |
| Security & privacy | [Threat model](docs/THREAT_MODEL.md) · [Security](docs/SECURITY.md) · [Cryptography](docs/security/CRYPTOGRAPHY.md) · [Security testing](docs/security/SECURITY_TESTING.md) · [Privacy](docs/PRIVACY.md) |
| Operations & deployment | [DEPLOYMENT](docs/DEPLOYMENT.md) · [OPERATIONS](docs/OPERATIONS.md) · [Observability](docs/operations/OBSERVABILITY.md) · [Runbook](docs/operations/RUNBOOK.md) · [Backup & recovery](docs/operations/BACKUP_AND_RECOVERY.md) |
| Contributor guidance | [AGENTS.md](AGENTS.md) |

## Repository layout

```
apps/web/                 React + TypeScript + Vite frontend and Playwright E2E
services/signaling/       Go signaling service (HTTP/config/logging foundation)
packages/protocol/        Shared Protocol v1 golden fixtures (signaling + crypto vectors)
deploy/                   Compose models, Caddy, coturn, environment template
scripts/                  POSIX validation, license, dependency and E2E scripts
docs/                     Architecture, protocol, security, operations, ADRs
.github/                  CI workflow and Dependabot configuration
```

## License

[MIT](LICENSE) © PeerDrop contributors.
