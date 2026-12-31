# PeerDrop — Product Requirements

- **Status:** Living document. Day 1 (foundation) defines the product and the contracts the runtime milestones must satisfy.
- **Version:** 0.1 (pre-release)
- **Related documents:** [System architecture](SYSTEM_ARCHITECTURE.md) · [Protocol specification](PROTOCOL_SPEC.md) · [Threat model](THREAT_MODEL.md) · [Security](SECURITY.md) · [Privacy](PRIVACY.md) · [UI design system](UI_DESIGN_SYSTEM.md) · [Project state](../PROJECT_STATE.md)

## 1. Product summary

PeerDrop is a browser-based, privacy-first peer-to-peer file-transfer tool. A sender creates a temporary
session and shares an invitation link with one receiver. The receiver opens the link, both browsers
negotiate a WebRTC connection through a small Go signaling service, complete an authenticated
end-to-end encrypted handshake, and then move file data directly between the browsers — or through a
self-hosted coturn relay when the network requires it.

The Go signaling service coordinates setup only. It never receives file bytes, file names, file sizes,
derived encryption keys, or the invitation's pairing secret.

### Core promise

| Promise | Meaning |
| --- | --- |
| Private by design | File contents are never uploaded to, stored on, or logged by an application server. Payloads are sealed in the browser with AES-256-GCM before they reach the data channel. |
| Direct when possible | WebRTC prefers a browser-to-browser path. TURN relays ciphertext only when NAT or firewall conditions require it, and the UI never claims a transfer was direct unless it was. |
| Explicit consent | The receiver sees an authenticated, decrypted manifest and must accept before any file chunk is scheduled. |
| Honest status | Signaling-connected, negotiating, authenticating, ready, transferring, verifying, and complete are distinct states. Success is shown only after all bytes are authenticated and finalized. |
| No mandatory accounts | The core flow works without registration, cookies, or persistent identities. |
| Cost-aware | The reference deployment targets a single free-tier Linux VM. Free tiers are constrained and are never represented as unlimited or highly available. |

### What PeerDrop is not

- Not a cloud drive, permanent file host, backup service, or social file-sharing network.
- Not anonymous. WebRTC networking can expose IP addresses to the other peer and to relay infrastructure.
- Not a guarantee of direct connectivity, unlimited file size, unlimited bandwidth, or uptime on free infrastructure.
- Not a substitute for a professional security audit. Documents describe a reviewed design target; implementation claims are tracked with evidence in [PROJECT_STATE.md](../PROJECT_STATE.md).

## 2. Goals, non-goals, and constraints

### Goals

1. A first-time user can send files from one browser to another without installing software or creating an account.
2. No file plaintext, key material, or pairing secret ever reaches the signaling service or server logs.
3. A receiver cannot be tricked into receiving data without seeing an authenticated manifest and explicitly accepting it.
4. Interrupted, cancelled, or failed sessions end in truthful, understandable states and release local resources.
5. Every security-relevant behavior is documented, testable, and gated by automated checks.
6. The public reference deployment can be operated for $0 recurring cost when a suitable free-tier VM, DNS name, and free egress allowance exist.

### Non-goals (v1 baseline)

- Multi-party rooms, public discovery, user accounts, profiles, or persistent transfer history.
- Server-side storage, previews, scanning, transcoding, or backups of files.
- Transfers that continue while both browsers are closed or that survive browser restarts without a new handshake.
- Native desktop/mobile applications or browser extensions.
- Paid infrastructure, paid TURN providers, or commercial SLAs.
- Anonymity or censorship circumvention.

### Constraints

- Browser-only client: React 19, TypeScript strict mode, Vite, Tailwind CSS.
- Signaling: Go 1.27.5, standard library only in Day 1; a small WebSocket library may be added once pinned and reviewed.
- Cryptography: browser Web Crypto primitives only (ECDH P-256, SHA-256, HKDF-SHA-256, HMAC-SHA-256, AES-256-GCM). No custom ciphers, KDFs, or random number generators.
- Deployment: Docker Compose on a single Linux host behind Caddy, with self-hosted coturn.
- Zero-cost target is a constraint, not a guarantee (see [Zero-cost reality](#7-zero-cost-reality)).

## 3. Users and core journeys

### Sender journey

1. Opens PeerDrop over HTTPS, sees a truthful service-health indicator and browser capability report.
2. Creates a session. The service issues an unguessable transfer identifier and expiry; the browser adds a
   browser-generated 256-bit pairing secret in the URL **fragment** (`#/join/<transferId>.<pairingSecret>`).
3. Shares the invitation link over a separate trusted channel. The fragment never reaches the server.
4. Waits for the receiver and sees presence and expiry information.
5. Selects one or more files, reviews the manifest to be offered, and waits for acceptance.
6. After the authenticated handshake and safety-code confirmation, streams encrypted chunks under backpressure.
7. Sees completion only after the receiver confirms every file was authenticated, byte-counted, finalized, and verified.

### Receiver journey

1. Opens the invitation link. The browser validates the canonical fragment shape, keeps the pairing secret
   in memory only, and removes it from the address bar with `history.replaceState`.
2. Joins the session identified by `transferId`.
3. Completes the WebRTC connection and E2EE handshake, compares the displayed safety code through a trusted channel, and confirms it.
4. Reviews the decrypted manifest (display-safe names, sizes, MIME hints) and explicitly accepts or rejects.
5. Accepts a destination (direct-to-disk where supported, otherwise a memory-bounded download fallback with a warning) and watches progress.
6. Receives a verified completion state and saves the files. Nothing is auto-opened or executed.

### Error and edge cases

| Situation | Required behavior |
| --- | --- |
| Invitation malformed, expired, or full | Safe, generic error; no room-state leak to third parties; sender sees the session expire. |
| Receiver rejects | Sender is told the offer was declined; zero file chunks were sent; pending state is cleared. |
| Handshake or safety code mismatch | Both sides abort before any manifest or file data is exchanged; no keys are retained. |
| WebSocket drops during setup | Client may reattach with its in-memory resume token within the room TTL; otherwise the session expires cleanly. |
| DataChannel closes mid-transfer | Transfer is marked incomplete/failed on both sides; partial output is never presented as verified. |
| Write or permission failure | Stop writing safely, report the failure, and offer a restart from the beginning where possible. |
| AEAD frame authentication failure | Abort immediately; discard unverified output; never retry with fallback keys or accept plaintext. |
| Browser tab closes | Server TTL and peer channel closure clean up; no server-side file remnants exist. |

## 4. Functional requirements

| ID | Requirement | Acceptance evidence | Day 1 status |
| --- | --- | --- | --- |
| FR-01 | Create a temporary one-to-one session with a high-entropy server-issued transfer ID and browser-side expiry handling. | Unit tests for invitation/token validation; signaling integration tests for creation and expiry. | Partial: invitation fragment parsing/encoding implemented and tested; signaling endpoint returns `501 NOT_IMPLEMENTED`. |
| FR-02 | Join using a valid invitation; invalid, expired, or occupied rooms fail safely. | Integration tests for valid/invalid/expired/full joins. | Not implemented (design in [PROTOCOL_SPEC.md](PROTOCOL_SPEC.md)). |
| FR-03 | Peer presence and departure are accurate. | Signaling tests for join/leave/reconnect projections. | Not implemented. |
| FR-04 | Relay validated SDP and ICE between the two authorized members only. | Two-client integration test; origin/authorization tests. | Not implemented; `/ws` enforces origin allowlist, then returns 501. |
| FR-05 | Authenticate the cryptographic handshake with transcript binding and a user-compared safety code. | Known-answer tests, mismatch/abort tests, safety-code vectors. | Not implemented; design in [CRYPTOGRAPHY.md](security/CRYPTOGRAPHY.md). |
| FR-06 | Propose, accept, and reject transfers; receiver consent is enforced by protocol, not only UI. | Manifest tests and integration tests proving no chunks before acceptance. | Not implemented; manifest validation rules specified. |
| FR-07 | Transfer multiple files in bounded chunks. | Byte-identical multi-file integration/E2E output including empty, small, and large files. | Not implemented. |
| FR-08 | Apply backpressure so a slow receiver cannot cause unbounded memory growth. | Slow-consumer test measuring queue bounds; `bufferedAmount` gating. | Not implemented; algorithm specified. |
| FR-09 | Verify received data; reject tampered, missing, duplicated, or reordered chunks. | Negative frame tests and integrity failure tests. | Not implemented. |
| FR-10 | Cancel, disconnect, and clean up idempotently. | Unit tests for terminal transitions and cleanup; E2E cancel test. | Partial: 12-state client session machine, terminal immutability, and cleanup targets specified; no live resources yet. |
| FR-11 | Graceful session expiry. | Room TTL and draining tests; terminal UI states. | Not implemented. |
| FR-12 | No server-side file storage. | Code review, log allowlist tests, network capture showing no file bytes to signaling. | Invariant upheld by architecture and Day 1 log tests; no transfer path exists yet. |

## 5. Non-functional requirements

### Security and privacy

- TLS 1.2+ at the edge (Caddy defaults; HTTPS-only production origin policy), HSTS, strict CSP, no third-party runtime assets.
- Explicit origin allowlist; no wildcard origins in production; HTTP security headers on both the edge and signaling responses.
- Application-level E2EE with peer authentication, per-direction keys, unique nonces, and AAD-bound frame headers.
- Fail-closed production configuration validation at startup.
- Privacy-safe structured logs: no payloads, keys, pairing secrets, SDP/ICE bodies, filenames, or raw invitation tokens.
- Documented threat model with residual risks, reviewed at every protocol or deployment change.

### Reliability and performance

- Bounded chunks and queues; a single controlled sender loop; backpressure via `bufferedAmount` and `bufferedamountlow`.
- Streamed reads/writes where supported; no whole-file buffering in memory for large files.
- Smoothed throughput and approximate ETA; no fabricated progress.
- Target UI: 60 fps interactions on a modest laptop; crypto/IO work must not block input.

### Accessibility and compatibility

- WCAG 2.2 AA target: keyboard operation, visible focus, semantic landmarks, accessible dialogs, live-region state announcements, reduced-motion support, and sufficient contrast.
- Supported-browser claims require real tests recorded in [COMPATIBILITY.md](COMPATIBILITY.md). Chromium is tested in CI; Firefox, WebKit/Safari, and mobile are untested until evidence exists.

### Maintainability

- Strict TypeScript, ESLint with zero warnings, Prettier, `gofmt`, `go vet`, unit/integration/E2E tests.
- Versioned wire protocol with documented canonical encoding and compatibility rules.
- Seven ADRs record the load-bearing decisions ([docs/adr](adr/)).
- Pinned dependencies, lockfiles, CI gates for audits, secret scanning, image builds, and HIGH/CRITICAL image vulnerability scans.

## 6. Delivery milestones

Each milestone is a complete vertical slice with evidence recorded in [PROJECT_STATE.md](../PROJECT_STATE.md).

| Milestone | Scope | Exit criteria |
| --- | --- | --- |
| **Day 1 — Foundation (current)** | Repository, frontend shell, invitation and state-machine modules, Go HTTP/signaling skeleton, hardened deployment assets, CI, complete documentation. | All Day 1 checks pass; `/healthz` and `/readyz` live; no fake transfer controls; docs and state report accurate. |
| **Day 2 — Signaling and rooms** | WebSocket upgrade, protocol validation, in-memory rooms, join/create/resume/leave, SDP/ICE relay, rate limits, TURN credential minting, expiry. | Two clients exchange signaling messages through a real room; negative protocol/rate-limit tests pass. |
| **Day 3 — Encrypted data plane** | WebRTC negotiation, DataChannel framing, ECDH/HKDF/AES-GCM handshake, safety-code confirmation, manifest accept/reject. | Two isolated browser contexts reach verified READY; tampered transcript or frame aborts. |
| **Day 4 — Transfer engine** | Bounded chunk streaming, backpressure, progressive writing, verification, cancellation, cleanup. | Byte-identical single and multi-file E2E transfer, slow-receiver and cancel tests pass. |
| **Day 5 — Hardening and deploy** | Firefox/WebKit trials, accessibility pass, load/abuse tests, real VM deployment verification, release notes. | Deployment verification checklist in [DEPLOYMENT.md](DEPLOYMENT.md) completed with commit SHA and known limitations. |

## 7. Zero-cost reality

The $0 recurring-cost target depends on free resources outside this repository's control: free-tier VM
eligibility, CPU/RAM limits, egress quotas, idle reclamation, and a free DNS/subdomain provider. A TURN
relay can forward the full transfer and consume meaningful bandwidth; quotas are deliberately conservative
(`total-quota=64`, `max-bps=5000000`, 41 relay ports by default). There is no uptime SLA. If free capacity is
exhausted, PeerDrop must report a clear capacity/unavailable condition and never silently bypass limits.

## 8. Success measures

| Dimension | Measure |
| --- | --- |
| Transfer correctness | Two isolated browser contexts produce byte-identical output for single and multiple files (Day 4+). |
| Privacy | No file bytes, keys, or pairing secrets in signaling, logs, or server storage; verified by tests and log inspection. |
| Security | Handshake, peer verification, nonce discipline, authorization, validation, and rate limits have passing tests (Day 2–4). |
| Reliability | Disconnects, rejection, cancellation, timeouts, expiry, and backpressure end in the specified states. |
| Accessibility | Keyboard-only E2E flow passes with announced state changes and reduced-motion respected. |
| Operability | Reproducible deploy, health/readiness, structured logs, scan-clean images, and an accurate status report. |

## 9. Risks and open questions

- **Browser support breadth:** File System Access and OPFS availability varies; Firefox and WebKit need real tests before being listed as supported.
- **Large-file integrity:** Web Crypto has no streaming digest. The design uses per-chunk AEAD plus optional SHA-256 for files within a bounded size; whole-file digest claims must match what was actually computed.
- **Signaling operator trust:** The operator controls the origin and signaling. Application E2EE plus out-of-band safety-code comparison mitigates active signaling attacks; a malicious origin, compromised dependency, or compromised build pipeline remains a residual risk.
- **TURN capacity and abuse:** A public relay attracts abuse; short-lived HMAC credentials, quotas, restricted port ranges, and monitoring are mandatory before enabling TURN credentials.
- **Free-tier volatility:** Availability and quotas may change without notice; operational docs treat them as constraints, not guarantees.
