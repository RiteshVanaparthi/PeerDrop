# Module Boundaries and Dependency Rules

- **Status:** The Day 1 repository structure is implemented; planned modules are marked. Import-direction rules are
  enforced by review/TypeScript project layout, not yet by an automated dependency-cruiser rule.
- **Related:** [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md) · [SESSION_STATE_MACHINE.md](SESSION_STATE_MACHINE.md)

## 1. Principles

1. **One reason to change per module.** UI rendering, local session state, protocol codecs, transport, and
   cryptography are separate modules with explicit boundaries.
2. **Pure core, thin edges.** State machines, codecs, validators, and framing are pure functions/classes with no DOM,
   network, timers, or storage; edges (React components, WebSocket, WebRTC, IndexedDB/OPFS) adapt them.
3. **Strict dependency direction.** Domain and protocol code never imports UI, browser transport, or storage.
4. **No cross-language sharing.** TypeScript and Go each implement the protocol from the same documented fixtures;
   neither imports or generates code from the other in Day 1. Shared golden fixtures are a planned artifact.
5. **No secret leakage by construction.** Secret-bearing modules expose the smallest possible API; UI receives
   status/display values, not raw keys or tokens. Security-critical comparisons happen in Web Crypto/constant-time
   helpers, never in components.

## 2. Current repository layout

```
apps/web/
  src/
    main.tsx                      React entry point (DOM edge)
    app/
      App.tsx                     Page shell composition (UI edge)
      App.test.tsx
    components/                   Presentational + Radix dialog components (UI edge)
    hooks/
      useServiceHealth.ts         Fetch edge for /healthz; returns status only
    domain/
      sessionMachine.ts           Pure session transition table (IMPLEMENTED)
      sessionMachine.test.ts
    features/pairing/
      invitation.ts               Pure fragment codec, RNG + history helper (IMPLEMENTED)
      invitation.test.ts
    lib/
      browserCapabilities.ts      Pure capability detector over an injected env (IMPLEMENTED)
      browserCapabilities.test.ts
    test/setup.ts                 Vitest/jsdom setup
    index.css                     Tailwind v4 theme + component classes
  tests/e2e/app.spec.ts           Playwright foundation-shell spec
  public/, index.html, vite.config.ts, tsconfig*.json, eslint.config.js, playwright.config.ts

services/signaling/
  cmd/server/main.go              Flag parsing, config load, signals, serve/shutdown, healthcheck mode
  cmd/server/main_test.go
  internal/config/config.go       Environment parsing, validation, origin canonicalization
  internal/httpserver/server.go   HTTP routes, origin gate, middleware, privacy-safe request logs
  internal/logging/logger.go      slog JSON (production) / text (development)
  internal/healthprobe/probe.go   Distroless healthcheck client
  Dockerfile, go.mod
```

## 3. Planned frontend modules (Days 2–4)

| Planned path (subject to refinement) | Responsibility | May import | Must not import |
| --- | --- | --- | --- |
| `src/domain/sessionMachine.ts` | Legal session transitions + purposes | nothing | React, DOM, networking, crypto, storage |
| `src/domain/transferMachine.ts` | Manifest/chunk/verification state transitions | domain types | React, transport, crypto adapters (receives verified events) |
| `src/protocol/` | Message schemas, strict validators, binary frame codec, canonical base64url, constants | domain types | React, WebRTC/WebSocket objects, Web Crypto key material (only typed bytes) |
| `src/crypto/` | Handshake transcript, HKDF schedule, confirm MAC, safety code, AEAD frame seal/open via Web Crypto | Web Crypto, `protocol` | React, direct network/storage, logging |
| `src/transport/signalingClient.ts` | WebSocket lifecycle, reconnect/resume, typed envelope dispatch, rate-limit backoff | `protocol`, `domain` | React, crypto, files |
| `src/transport/webrtc.ts` | `RTCPeerConnection`, ICE, DataChannel setup, `bufferedAmount` backpressure surface | `protocol` | React, filesystem, key derivation |
| `src/transfer/` | Manifest validation, chunk scheduling, progressive writers, digest checks, cleanup | `protocol`, `transport` abstractions, storage writer interface | React |
| `src/storage/` | Destination writers (File System Access, OPFS, bounded Blob fallback), local cleanup manifest (IndexedDB, no secrets) | browser APIs | crypto keys/secrets, React |
| `src/features/pairing/` | Invitation, join flow state adapter, safety-code UI adapter | `domain`, `protocol`, `transport` | raw crypto internals |
| `src/workers/` (only if profiling requires) | Off-main-thread hashing/framing as needed | `crypto`, `protocol` | DOM |

Import direction (top may import lower, never reverse):

```
UI (app/, components/, hooks/)
        │
features/ (pairing UI adapter, transfer UI adapter)
        │
transfer/ ──▶ storage/
        │
transport/ (signaling, webrtc)
        │
crypto/ ──▶ protocol/ ──▶ domain/
        │
lib/ (pure browser helpers)
```

`crypto/` and `protocol/` are siblings with a deliberate narrow edge: `crypto` consumes validated byte structures
from `protocol`; `protocol` never depends on Web Crypto keys. One-way imports only; no barrel-file cycles.

## 4. Planned Go packages (Day 2+)

| Planned package | Responsibility |
| --- | --- |
| `internal/config` (exists) | Extend with room TTL, idle timeout, reconnect grace, connection/room caps, WS message size, rate limits, TURN endpoint/secret file path/TTL. Fail closed on invalid values. |
| `internal/httpserver` (exists) | Keep HTTP health/readiness/middleware; mount WebSocket handler at `/ws`; trusted-proxy policy lives here. |
| `internal/ws` or `internal/session` (new) | Connection lifecycle: read loop with pre-decode size limit, bounded writer queue, ping/pong, close codes. |
| `internal/room` (new) | In-memory room store, single-owner locking, slots, hashed resume tokens, expiry/reconnect timers, ceiling caps, optional TURN issuer interface. |
| `internal/protocol` (new) | Envelope/message structs, strict decoders (unknown fields, duplicate keys, canonical base64url), validation limits, static error codes. |
| `internal/turn` (new) | Short-lived coturn TURN REST credential minting from secret file; secret never logged; pure HMAC function + clock injection. |
| `internal/ratelimit` (new) | Bounded token buckets keyed by validated client identity; expiry/cleanup; no unbounded maps. |
| `internal/logging` (exists) | Allowlisted event helpers; compile-time field whitelist helpers for WS events. |

Go import rule: `cmd/server` wires packages; `internal/room` must not own sockets or JSON I/O directly; handlers
translate wire messages into room operations, which keeps state-machine tests deterministic and race-free.

## 5. Boundary contracts

### Web ↔ app

- `useServiceHealth` is the only current network call: same-origin `GET /healthz`, `credentials: "omit"`,
  `cache: "no-store"`, abort on unmount; accepts only JSON with `status: "ok"` and `service: "peerdrop-signaling"`.
- Invitation parsing belongs to `features/pairing/invitation.ts`; components/route adapters call it once during
  startup, strip the fragment, and keep tokens out of props/state rendered to the DOM.

### Protocol ↔ transport

- Transport functions accept/return validated protocol messages; they never inspect SDP beyond schema limits, and
  never log payloads.
- Signaling WebSocket carries JSON only; DataChannel carries plaintext handshake text then AEAD binary frames only.
  A transport module cannot bypass the crypto layer to send chunks.

### Crypto ↔ everything else

- Keys are `CryptoKey` handles or short-lived typed arrays owned by the crypto/transfer layer. UI receives statuses,
  safety-code string (display only), and byte counts. Nothing logs, serializes, or persists keys.
- Frame parsing checks lengths before allocating/decrypting. AEAD failure returns a single fatal error class; no
  caller can request "ignore authentication failure".

### Transfer ↔ storage

- A `DestinationWriter` interface (planned): `init(fileSpec)`, `write(chunk, fileIndex, chunkIndex)`,
  `finalize(fileIndex)`, `abortAll()`, with an explicit capability declaration per backend. Storage never sees
  keys; transfer never calls browser save APIs directly.

## 6. What is enforced today vs. planned

| Rule | Today | Planned enforcement |
| --- | --- | --- |
| Pure `sessionMachine.ts`, `invitation.ts`, `browserCapabilities.ts` have no React/DOM imports | Enforced by code review + tests running in node/jsdom without docs | ESLint `no-restricted-imports` zones |
| No file/secret logging on server | Unit tests inspect log output for query/header/secret-like inputs | Extend log-allowlist tests to WS/TURN events |
| No raw HTML injection in React | No `dangerouslySetInnerHTML`; strict CSP blocks inline/remote scripts | Keep lint rule; CSP header test in Caddy integration |
| Go handler/room separation | HTTP server packages separate; room packages do not exist yet | Package ownership + `go vet`/tests |
| Shared protocol fixtures across TS/Go | Seeded (`packages/protocol/fixtures/`), verified by Go fixture tests | Wire directly into TS/Go parsers as Days 2–3 land |
| No third-party crypto | None installed; Go stdlib only | `check-licenses.mjs`, `check-dependencies.sh`, `go list -m all` check |
