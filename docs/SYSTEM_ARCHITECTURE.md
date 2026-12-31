# PeerDrop — System Architecture

- **Status:** Day 1 foundation is implemented; session, WebRTC, and transfer runtime components are design targets
  scheduled for Days 2–4. [PROJECT_STATE.md](../PROJECT_STATE.md) is the authoritative record of what exists.
- **Related:** [PRD](PRD.md) · [Protocol specification](PROTOCOL_SPEC.md) · [Threat model](THREAT_MODEL.md) · [Session state machine](architecture/SESSION_STATE_MACHINE.md) · [Module boundaries](architecture/MODULE_BOUNDARIES.md) · [ADRs](adr/)

## 1. Architecture at a glance

PeerDrop separates a small **control plane** from an encrypted **data plane**.

```
                         HTTPS (static app, /healthz, /readyz, /api/*) and WSS (/ws)
        +---------------------------------------------------------------+
        |                                                               |
  +-----v------+     control plane: rooms, presence, SDP, ICE     +-----v------+
  | Browser A  | <===============================================> | Browser B  |
  | React UI   |        Go signaling service (no file access)      | React UI   |
  | Web Crypto |                                                   | Web Crypto |
  | WebRTC     |                                                   | WebRTC     |
  +-----+------+                                                   +-----+------+
        |                                                                 |
        +---------------- WebRTC DataChannel (DTLS + app AES-GCM) --------+
                   direct path when possible; otherwise relayed
                                        |
                           STUN (candidate discovery)
                           coturn (authenticated TURN relay; sees ciphertext only)

  File payload:  Browser A  ==========================================>  Browser B
```

- **Control plane:** the Go signaling service terminates WebSocket sessions through Caddy, validates every message,
  maintains ephemeral rooms in memory, relays only SDP offers/answers and ICE candidates, and (from Day 2) mints
  short-lived TURN credentials. It never receives file bytes, manifests, keys, or the pairing secret.
- **Data plane:** WebRTC `RTCPeerConnection` + one ordered, reliable `RTCDataChannel`. The browsers run an
  application E2EE handshake over the DataChannel (ECDH P-256 → HKDF-SHA-256 → AES-256-GCM) and exchange
  encrypted control messages and file chunks.
- **Relay path:** coturn forwards WebRTC packets when direct connectivity fails. It can observe network metadata and
  traffic volume but not plaintext file contents.
- **Edge:** Caddy terminates TLS (automatic ACME), serves the static React build, applies security headers and CSP,
  and reverse-proxies `/healthz`, `/readyz`, `/api/*`, and `/ws` to the signaling container on a private network.

## 2. Component responsibilities

| Component | Responsibility | Must not do | Day 1 state |
| --- | --- | --- | --- |
| `apps/web` — React app | Render journeys, accessibility, capability detection, consent controls, truthful state display. | Own raw protocol state inside view components; render untrusted values as HTML; fake controls. | Implemented shell: landing, live health badge, readiness report, security dialog, honest Foundation preview. |
| `apps/web/src/domain` — session machine | Single source of truth for legal local session transitions. | Perform network or DOM work; allow transitions out of terminal states. | Implemented pure 12-state transition table with tests; not yet wired to live sessions. |
| `apps/web/src/features/pairing` | Invitation fragment encoding/parsing; in-memory secret handling. | Use query parameters for secrets; persist or transmit the pairing secret. | Implemented canonical parser/encoder with tests. |
| `apps/web/src/lib` | Browser capability inspection and safe utilities. | Render UI; claim support based on API presence alone. | Implemented capability detector with tests. |
| Planned `services/` (client) | Signaling client, WebRTC transport, transfer engine, crypto worker adapters. | Mix transport, crypto, and UI state. | Not created. |
| `services/signaling` | Config validation, HTTP surface, health/readiness, graceful shutdown; from Day 2: rooms, protocol validation, SDP/ICE relay, rate limits, TURN credential minting. | Receive, store, inspect, or log file payloads, keys, pairing secrets, or SDP bodies. | Implemented HTTP foundation + config/logging/healthcheck packages; `/ws` returns 501 after origin check. |
| coturn | Authenticated TURN relay with restricted ports, quotas, and no open-relay behavior. | Run unauthenticated; expose TLS/TCP relay listeners before they are verified. | Implemented hardened image and entrypoint; rendered config uses shared-secret auth, UDP only, `no-tcp-relay`, quotas. |
| Caddy edge | TLS, static assets, security headers/CSP, proxying, SPA fallback. | Expose the signaling container or admin API publicly. | Implemented and verified locally with a test certificate. |

## 3. Trust boundaries

| Boundary | Data crossing it | Trust posture |
| --- | --- | --- |
| Browser ↔ Internet edge (HTTPS/WSS) | Static assets, API responses, signaling JSON, source IP. | Untrusted network; TLS + explicit origin allowlist + strict validation. |
| Edge ↔ signaling (private Compose network) | Plain HTTP/WS on port 8080 inside an isolated bridge network. | Signaling is never published directly; only Caddy reaches it. |
| Browser ↔ signaling (WebSocket) | Room lifecycle, presence, SDP, ICE candidates, TURN credentials (Day 2+). | Hostile input. Server derives identity from the connection; never trusts client-supplied roles or membership. |
| Browser ↔ Browser (DataChannel) | Encrypted handshake, encrypted manifest/control messages, encrypted chunks. | Peer data is untrusted until authenticated and schema-validated; the sender is never trusted about completion. |
| Browser ↔ coturn | TURN authentication and relayed WebRTC packets. | Short-lived HMAC credentials (Day 2+), no plaintext access, quotas and restricted relay ports. |
| Operator ↔ host | Config, secrets, logs, container images. | Secrets live outside images and git; least-privilege containers; read-only root filesystems. |

The browser origin itself is inside the trust boundary for confidentiality claims: whoever serves or compromises
the JavaScript build can read client-side secrets. This is documented prominently in [THREAT_MODEL.md](THREAT_MODEL.md)
and in the in-app security dialog.

## 4. Request and session flows

### 4.1 Implemented today (Day 1)

```
Browser ──GET /──────────────▶ Caddy ──▶ static /srv (index.html, hashed assets)
Browser ──GET /healthz───────▶ Caddy ──▶ signaling ──▶ 200 {"status":"ok","service":"peerdrop-signaling"}
Browser ──GET /readyz────────▶ Caddy ──▶ signaling ──▶ 200 ready | 503 not_ready (draining)
Browser ──GET /ws────────────▶ Caddy ──▶ signaling ──▶ origin check ──▶ 403 ORIGIN_NOT_ALLOWED | 400 INVALID_REQUEST (query string) | 501 NOT_IMPLEMENTED
Browser (app fetch) ──GET /healthz──▶ same-origin Caddy/signaling ──▶ drives the "Signaling online" badge
GET /assets/<missing>────────▶ Caddy ──▶ 404 (never SPA fallback)
GET /join/<route>────────────▶ Caddy ──▶ index.html (SPA fallback; fragment never reaches the server)
```

### 4.2 Target session setup and transfer (Days 2–4)

```
Sender browser            Go signaling             Receiver browser          coturn / STUN
     │  session.create ───────▶│                          │                        │
     │◀── session.created ─────│  (transferId, expiry)     │                        │
     │  (browser generates pairingSecret in URL fragment)  │                        │
     │                         │◀────── session.join ──────│                        │
     │◀── peer.joined ────────▶│──────── peer.joined ─────▶│                        │
     │  ICE config request ───▶│ (short-lived TURN creds)  │                        │
     │◀── ice.config ──────────│──────── ice.config ──────▶│                        │
     │── signal.offer ────────▶│──── signal.offer ────────▶│                        │
     │◀── signal.answer ───────│◀─── signal.answer ────────│                        │
     │◀───────── trickled signal.ice candidates ──────────▶│── connectivity checks ─▶│
     │◀═════════════ RTCDataChannel open ═════════════════▶│                        │
     │─── ECDH hello ─────────────────────────────────────▶│                        │
     │◀── ECDH hello + key-confirmation MAC ───────────────│                        │
     │─── key-confirmation MAC ───────────────────────────▶│                        │
     │    both users compare and confirm the safety code   │                        │
     │◀══════════ encrypted manifest.propose ═════════════▶│                        │
     │◀══════════ manifest.accept / reject ════════════════│                        │
     │◀══════════ encrypted file chunks (bounded) ════════▶│ (direct or TURN relay) │
     │◀══════════ transfer.complete / verified ════════════│                        │
```

Signaling messages are relayed only between the two members of a room and only in legal states. Transfer
proposals, consent, cancellation, completion, and all file data travel exclusively on the encrypted DataChannel.
The full wire contracts are in [PROTOCOL_SPEC.md](PROTOCOL_SPEC.md).

## 5. State ownership

| State | Owner | Notes |
| --- | --- | --- |
| Room occupancy, expiry, signaling projection (`WAITING_FOR_PEER → PAIRED → NEGOTIATING → SIGNALING_COMPLETE → CLOSING → CLOSED/EXPIRED`) | Go signaling service, in memory. | Process restart loses rooms by design ([ADR 0003](adr/0003-in-memory-ephemeral-sessions.md)). |
| Client session state (`CREATED … COMPLETED/CANCELLED/EXPIRED/FAILED`) | Browser domain layer, 12 states. | The server only learns what signaling exposes; clients own `AUTHENTICATING`, `READY`, `TRANSFERRING`, `PAUSED`. |
| Transfer state (`IDLE → OFFERED → ACCEPTED → PREPARING → TRANSFERRING → VERIFYING → FINALIZING → COMPLETED`, plus reject/cancel/fail/expiry branches) | Browser transfer domain (planned). | Completion requires receiver-side authentication, byte-count, digest (where computed), and writer finalization. |
| Cryptographic context | Browser memory only. | Ephemeral keys, derived directional keys, nonce counters, transcript hash; never persisted or sent to the server. |
| Pairing secret | Browser memory only. | Parsed from the URL fragment, stripped with `history.replaceState`, never sent or stored. |

The canonical transition tables live in [architecture/SESSION_STATE_MACHINE.md](architecture/SESSION_STATE_MACHINE.md)
and are mirrored by `apps/web/src/domain/sessionMachine.ts` (tested).

## 6. Deployment topology

```
                    Internet
                       │  TCP 80/443, UDP 443 (Caddy HTTP/3), UDP 3478 + UDP 49160-49200
                       ▼
        ┌──────────────────────────────────────────────┐
        │  Single Linux VM (Docker Compose, project)   │
        │                                              │
        │  caddy  ──private bridge──▶  signaling       │
        │  (80/443,                    (distroless,    │
        │   read-only,                  nonroot 65532, │
        │   cap NET_BIND_SERVICE)       read-only)     │
        │                                              │
        │  coturn (host network, read-only,            │
        │          nobody 65534, cap_drop ALL)         │
        │                                              │
        │  volumes: caddy_data, caddy_config           │
        │  secret:  /run/secrets/turn_shared_secret    │
        └──────────────────────────────────────────────┘
```

- `deploy/compose.yaml` is the production model: read-only root filesystems, `cap_drop: ALL` (Caddy re-adds only
  `NET_BIND_SERVICE`), `no-new-privileges`, non-root users, CPU/memory/PID limits, bounded `json-file` logs,
  healthchecks, and a graceful-shutdown window.
- coturn uses host networking because TURN relay ports and public-IP advertisement must be directly reachable. Its
  entrypoint validates inputs, renders `/tmp/turnserver.conf` from a Docker secret, and `exec`s `turnserver`.
- `deploy/compose.dev.yaml` runs Vite and `go run` with read-only sources, dropped capabilities, loopback-published
  ports, and configurable host ports (`PEERDROP_DEV_WEB_PORT`, `PEERDROP_DEV_SIGNALING_PORT`).
- Docker base images are pinned by tag and digest. Caddy is built from source with the pinned Go toolchain and patched
  transitive modules because the official Caddy 2.11.9 image carried fixable HIGH CVEs at build time; coturn removes the
  base image's `cap_net_bind_service` file capability so it can run with `cap_drop: ALL` on unprivileged ports.

Operational details: [DEPLOYMENT.md](DEPLOYMENT.md) and [OPERATIONS.md](OPERATIONS.md).

## 7. Security architecture summary

- **Invitation model:** 256-bit server-generated `transferId` plus 256-bit browser-generated `pairingSecret` in the
  URL fragment. The fragment is never sent in HTTP requests or to the signaling server. Parsing enforces canonical
  base64url and strips the fragment from history before any network work.
- **Join admission:** the signaling service authorizes room occupancy by `transferId`. Possession of the pairing secret
  is proven end-to-end during the E2EE handshake (it is mixed into key derivation) plus explicit safety-code
  confirmation. An attacker who learns `transferId` but not the secret can at most occupy the second slot and cause a
  failed handshake (documented DoS risk, mitigated by expiry and abort).
- **Handshake:** ephemeral ECDH P-256 per session; canonical length-prefixed transcript containing version, suite,
  `transferId`, roles, public keys, and nonces; HKDF-SHA-256 salted with a pairing-secret-derived salt derives distinct
  directional AES-256-GCM keys, confirmation HMAC keys, nonce prefixes, and a safety-code seed; 16-digit safety code.
  See [security/CRYPTOGRAPHY.md](security/CRYPTOGRAPHY.md).
- **Frames:** one binary frame format with a 52-byte header authenticated as AAD, deterministic 96-bit nonces
  (8-byte per-key prefix + 32-bit counter), strict counter/sequence enforcement, 64 KiB plaintext cap, and immediate
  abort on authentication failure.
- **Edge and HTTP hardening:** strict CSP (`script-src 'self'`, no third-party origins, `frame-ancestors 'none'`),
  HSTS, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy: no-referrer`, COOP/CORP, Permissions-Policy,
  `Cache-Control: no-store` on dynamic responses, immutable caching only for hashed assets.
- **Logging:** structured allowlisted fields only (method, route label, status, byte count, duration, client IP for
  HTTP; lifecycle event names from Day 2). No headers, query strings, bodies, SDP/ICE, tokens, keys, or filenames.

## 8. Reliability and failure model

- **Config fail-closed:** production requires explicit listen address, HTTPS origins, non-debug logging; invalid
  values fail startup with exit code 2 and no secret echoing.
- **Graceful shutdown:** SIGTERM marks `/readyz` as `503 not_ready` (`draining`) while in-flight HTTP requests drain
  within `SHUTDOWN_TIMEOUT` (default 10s); Compose allows 15s before SIGKILL. Day 2+ must notify WebSocket peers and
  close rooms within the same budget.
- **Ephemeral rooms:** a signaling restart destroys rooms. Clients must surface an expired/failed session and offer a
  fresh start; resumability across restarts is out of scope (see [ADR 0003](adr/0003-in-memory-ephemeral-sessions.md)).
- **Transient vs. durable recovery:** the in-memory resume token only helps a WebSocket reconnect within the same
  server process and room TTL. It is not transfer resumability. A lost peer connection or browser process ends the
  session and requires a new handshake and transfer.
- **Reconnect policy (target):** DataChannel `disconnected` gets a bounded grace period before terminal failure.
  v1 does not perform ICE restarts or channel renegotiation: recovery after a lost connection requires a new session,
  a fresh E2EE handshake, and transfer from byte 0. Only a signaling WebSocket reconnect within the same live room can
  use the in-memory resume token.

## 9. Repository layout

```
apps/web/                 React + TypeScript + Vite frontend (shell, invitation, state machine, capabilities)
services/signaling/       Go 1.27.5 signaling service (cmd/server, internal/{config,httpserver,logging,healthprobe})
deploy/
  compose.yaml            Production topology (Caddy + signaling + coturn)
  compose.dev.yaml        Development topology (Vite + go run)
  caddy/                  Caddyfile + Caddy/web build Dockerfile
  coturn/                 Hardened coturn Dockerfile + entrypoint renderer
  .env.example            Production variable template (placeholders only)
scripts/                  POSIX check scripts, dependency/license/E2E gates, root Makefile
docs/                     Product, architecture, protocol, security, operations, ADRs
.github/workflows/ci.yml  CI: web, Go (race), E2E, Compose/Caddy, images + Trivy, secrets/deps/licenses
```

## 10. Key decisions

| ADR | Decision |
| --- | --- |
| [0001](adr/0001-go-signaling-service.md) | Go 1.27.5 stdlib-first signaling service with a deliberately small HTTP surface. |
| [0002](adr/0002-browser-webrtc-data-channel.md) | Browser WebRTC DataChannel as the data plane with application-level E2EE on top. |
| [0003](adr/0003-in-memory-ephemeral-sessions.md) | Ephemeral in-memory rooms; no persistence; restart destroys sessions. |
| [0004](adr/0004-self-hosted-coturn.md) | Self-hosted coturn for TURN with shared-secret auth, UDP-only relay, quotas. |
| [0005](adr/0005-pairing-e2ee-protocol.md) | Fragment-hosted pairing secret plus ECDH/HKDF/AES-GCM handshake and safety-code confirmation. |
| [0006](adr/0006-browser-storage-and-secrets.md) | Secrets stay in memory; IndexedDB/OPFS only for non-secret local bookkeeping and staging. |
| [0007](adr/0007-zero-cost-single-vm-deployment.md) | Single free-tier Linux VM with Compose and explicit zero-cost caveats. |
