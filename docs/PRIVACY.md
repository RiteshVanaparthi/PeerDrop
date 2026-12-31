# PeerDrop — Privacy

- **Status:** Day 1 foundation. This document separates what the software does **today** from what the planned runtime
  will do. The authoritative test evidence is in [PROJECT_STATE.md](../PROJECT_STATE.md).
- **Related:** [Threat model](THREAT_MODEL.md) · [Security](SECURITY.md) · [Operations](OPERATIONS.md) · [Cryptography](security/CRYPTOGRAPHY.md)

## 1. Privacy summary

- **No accounts, no cookies, no analytics, no advertising, no tracking pixels, no third-party runtime requests.**
- **No file upload.** There is no server-side file storage, preview, scanning, or backup. File bytes are designed to move
  only between the two browsers (directly or as ciphertext relayed by TURN).
- **No file names or sizes at the server.** Manifests are designed to travel only inside encrypted DataChannel messages.
- **No pairing secret at the server.** The pairing secret lives in the URL fragment and browser memory only.
- **Honest limits:** the signaling service, TURN relay, and hosting provider still observe network metadata (such as IP
  addresses, timing, and traffic volume). PeerDrop is not anonymous.

## 2. Who can see what

| Data | Sender browser | Receiver browser | Signaling service (memory/logs) | coturn / network path | Hosting provider / operator |
| --- | --- | --- | --- | --- | --- |
| File contents | Yes (source) | Yes (destination) | **Never** | Ciphertext only (WebRTC DTLS + app AES-GCM) | Ciphertext/relayed encrypted packets; container/volume access does not contain files |
| File names, sizes, MIME hints (manifest) | Yes | Yes | **Never** | Ciphertext only | Never in plaintext |
| Pairing secret | Yes (memory + link) | Yes (memory, stripped from URL) | **Never** | Never (not in TLS requests) | Not on disk or in logs |
| E2EE keys, transcript, safety code seed | Yes (memory only) | Yes (memory only) | Never | Never | Never |
| `transferId` | Yes | Yes | Yes (memory; should not be logged raw) | Visible only if sent over DataChannel payloads (encrypted) or to TURN as opaque traffic | In process memory only while room lives |
| `resumeToken` | Yes (memory only) | Yes (memory only) | Yes (memory; server stores only SHA-256) | TLS-protected | Memory only |
| WebSocket source IP, connection times, message counts/sizes | — | — | Yes (immediate peer address; currently the Caddy proxy in production) | — | Docker/host network stack; see §5 |
| SDP / ICE candidates (incl. IP addresses and ports) | Yes | Yes | Yes, transiently in memory while relaying; must never be logged | Peer/relay connectivity reveals candidates to the other peer and selected path | Process memory; not persisted |
| TURN credentials (temporary) | Planned: yes (memory) | Planned: yes (memory) | Planned: minted in memory; secret never sent to browser | coturn validates; sees allocations, relayed packet endpoints, duration, volume | Not logged with credential values |
| HTTP access metadata (method, route label, status, bytes, duration, immediate client IP) | — | — | Yes, for non-health requests and errors (structured logs) | — | Container logs retained per rotation policy |
| TURN relay metadata (client/peer addresses, relay ports, session durations, byte counts) | — | — | — | Yes (coturn `simple-log` to container stdout) | Container logs retained per rotation policy |
| ACME/TLS certificates and account data | — | — | — | — | Caddy `caddy_data`/`caddy_config` volumes (certificate, account key, config) |

Notes:

- **Day 1 reality check:** no sessions, SDP/ICE, TURN credentials, or file data exist yet. Rows marked "never" are
  architectural invariants upheld by the current code and docs; they become testable when Day 2–4 runtime ships.
- **Peer/server visibility of IP addresses:** WebRTC connectivity requires candidates that can reveal IP addresses to the
  other peer and, when relayed, to coturn. Browsers may use mDNS host-candidate obfuscation, but PeerDrop does not rely on
  it and does not promise anonymity.
- **Proxy address caveat (Day 1 finding):** in the production Compose topology, signaling sees Caddy's private container
  address as the remote peer, not the visitor's public IP. If Day 2 enables trusted-proxy headers for per-IP rate limits,
  signaling will process the real visitor IP; trust must be restricted to the proxy network and the change documented
  here and in the threat model.

## 3. What is collected today (Day 1)

| Surface | Data processed | Purpose | Storage/retention |
| --- | --- | --- | --- |
| Static site (`/`, `/assets/*`, SPA fallback) | Standard HTTP request (IP, headers, path) handled by Caddy; no access log directive is configured, so no access log is written by default. | Serve the app. | Not stored by the app; Caddy data/config volumes hold TLS material only. |
| `GET /healthz`, `GET /readyz` | Immediate client address, method, status, bytes, duration; handled in memory. | Liveness/readiness and the in-app health badge. | Successful responses are **not logged**. Non-2xx/3xx (e.g., `405`) are logged with the allowlisted fields. |
| Unknown paths and errors | Method, fixed route label (`unmatched`), status, bytes, duration, immediate client IP, timestamp. | Debugging and abuse detection. | Docker `json-file` log, rotated at 10 MB × 5 files per container (production Compose). |
| `GET /ws` | Origin header (validated, never logged), immediate client IP, status. | Origin policy gate; no session data yet. | Logged as route `/ws` with status; no upgrade exists yet. |
| Healthcheck process (`-healthcheck`) | Local HTTP request to `/healthz` inside the container. | Container health. | Not logged by the server. |
| coturn | Client/peer addresses, relay ports, allocations, traffic counters, auth failures; `simple-log` to stdout. | Relay service and abuse diagnostics. | Docker `json-file`, 10 MB × 5 files. |
| Frontend in the browser | Browser capability flags (computed locally), health badge request to same-origin `/healthz`. | Render readiness and service status. | No persistence; no cookies; no analytics; no third-party requests. |
| Invitation fragment helper (if a route uses it) | Fragment tokens held in JS memory only. | Pairing. | Memory only; stripped from the URL/history on receipt; lost when the tab closes. |

No names, email addresses, accounts, payment data, or precise location are requested or collected. No advertising or
analytics SDKs exist. Third-party runtime requests: none (fonts are bundled from `@fontsource-variable/*`; external links
to GitHub documentation are navigations only).

## 4. Logging policy and retention

### Day 1 log fields (implemented and tested)

- Allowed: timestamp, level, service (`peerdrop-signaling`), event message, `http.method`, `http.route` (fixed
  vocabulary: `/healthz`, `/readyz`, `/ws`, `unmatched`), `http.status`, `http.response_bytes`, `http.duration_ms`,
  `client.ip` (immediate remote address), and startup/shutdown lifecycle fields (environment, listen address, allowed
  origin **count**, timeouts).
- Never logged: request headers or bodies, query strings, `Origin` values, `Cookie`/`Authorization`, SDP/ICE payloads,
  WebSocket messages, `transferId`, `resumeToken`, pairing secret, TURN credentials/secret, filenames, file sizes, keys,
  transcripts, safety codes, raw URLs for unmatched routes (only the label `unmatched`).

### Planned (Day 2+) log allowlist

- Events: `session_created`, `peer_joined`, `peer_resumed`, `peer_left`, `room_expired`, `room_closed`, `signaling_error`,
  `rate_limited`, `turn_credentials_issued`, `turn_auth_failure` (from coturn metrics, if collected), `service_shutdown`.
- Fields: event name, generated room correlation ID (random, not the `transferId` or any token), role, server state, stable
  error code, frame/relay sizes only as aggregates, duration, immediate/proxy-trusted IP where justified. No message
  payloads, SDP/ICE, tokens, or file metadata.
- Retention: bounded by Docker log rotation; operators may forward logs to a collector only after updating this policy.
  No application database exists.

## 5. Hosting, operator, and legal exposure

- The reference deployment runs on a single VM chosen by the operator. The hosting provider can observe network metadata
  (IPs, volumes, timing) subject to its own policies. Logs live on the host's Docker logging backend (rotated `json-file`).
- Because no file contents, names, accounts, or persistent session records are stored by the application, there is no
  application dataset to sell, mine, or hand over. An operator could disclose transient metadata (e.g., source IPs in
  logs or live process memory) if legally compelled; this document does not promise otherwise.
- Backups: the project itself stores no backups of user data. Operators may back up configuration and TLS volumes as
  described in [OPERATIONS.md](OPERATIONS.md); those contain no file contents.

## 6. Browser storage and local data

- **Secrets:** pairing secret, `resumeToken`, E2EE private keys, derived keys, transcripts, and safety-code seeds are
  memory-only. Never placed in cookies, `localStorage`, `sessionStorage`, IndexedDB, OPFS, Cache Storage, service-worker
  caches, or logs. Reload/tab close discards them; the invitation must be re-shared or the session rejoined from scratch.
- **IndexedDB (planned, local-only):** may store non-secret bookkeeping such as schema version, local preferences, or
  cleanup markers so interrupted staging can be purged. It must never store pairing secrets, keys, resume tokens, or
  manifests.
- **Origin Private File System (planned, optional):** when direct-to-disk streaming is unavailable and the user proceeds,
  OPFS may stage in-progress received data locally. Staged data is cleared on cancellation, failure, completion, and via a
  startup/session-end cleanup sweep; the UI explains when local staging or memory-bounded Blob fallback is used. OPFS is
  never used for secrets.
- **Object URLs:** revoked on cleanup; downloads are user-initiated.
- Users can erase all local data through browser site-data controls. Server-side logs are bounded by Docker rotation and
  can be removed by the operator.

## 7. Cookies, analytics, and third parties

- No cookies or similar identifiers are set by the application. No `Set-Cookie` is issued by signaling.
- No analytics, telemetry, error-reporting SaaS, ad networks, social embeds, or third-party CDNs/fonts are loaded.
- Caddy's automatic ACME client contacts the certificate authority (Let's Encrypt by default) to obtain certificates for
  the configured domain; this is infrastructure traffic, not user tracking.

## 8. User choices and rights

- You choose which files to send; nothing is uploaded to a server.
- You choose whether to accept a transfer after reviewing the authenticated manifest.
- You control the destination (direct-to-disk where supported; otherwise a browser download).
- There is no account to delete. You can share invitations only over channels you trust, revoke a shared link by letting
  the session expire or cancelling it, and clear browser site data at any time.
- The service is not directed at children and does not knowingly collect personal information from anyone.

## 9. Changes and contact

Material changes to data handling, logging, storage, or third-party services must update this document in the same change
and be recorded in the review log below. Privacy questions can be raised via repository issues (without posting secrets or
personal data) or GitHub's private vulnerability reporting for sensitive matters.

| Date | Change |
| --- | --- |
| 2026-12-31 | Initial privacy policy for Day 1 foundation; documents implemented logging and planned data flows. |
