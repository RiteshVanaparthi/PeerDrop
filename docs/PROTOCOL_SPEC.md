# PeerDrop — Protocol Specification (v1)

- **Protocol version:** 1 (signaling JSON `v: 1`; DataChannel handshake `v: 1`; binary frame `version = 0x01`)
- **Status:** Complete design specification. **No signaling session, WebRTC, handshake, or transfer runtime is
  implemented in Day 1.** `/ws` performs the origin allowlist check and returns `501 NOT_IMPLEMENTED`. The implemented
  pieces are the invitation fragment codec (`#/join/<transferId>.<pairingSecret>`), the client session state table, and
  the capability detector. See [PROJECT_STATE.md](../PROJECT_STATE.md).
- **Detailed references:** [Signaling v1](protocols/SIGNALING_V1.md) · [DataChannel v1](protocols/DATA_CHANNEL_V1.md) · [Versioning](protocols/VERSIONING.md) · [Cryptography](security/CRYPTOGRAPHY.md) · [Session state machine](architecture/SESSION_STATE_MACHINE.md)

## 1. Scope and design rules

The protocol has two planes:

1. **Signaling plane (WebSocket `/ws`, JSON text messages):** room creation and joining, presence, SDP offer/answer and
   ICE candidate relay, TURN credential issuance, liveness, and clean closure. The server never sees file bytes,
   manifests, file names, sizes, derived keys, or the pairing secret.
2. **Data plane (`RTCDataChannel`, binary frames):** handshake, safety-code confirmation, encrypted control messages
   (manifest consent, verification, completion, cancellation) and encrypted file chunks.

Normative rules:

- All integers on the wire are unsigned and big-endian unless stated otherwise.
- Strict parsing: unknown fields, unknown enum values, duplicate JSON keys, non-canonical base64url, trailing bytes, and
  unsupported versions are rejected. There is no permissive "ignore and continue" mode.
- Identifiers: `transferId`, `pairingSecret`, `resumeToken`, and 32-byte MAC/digest values are **43-character unpadded
  base64url** encodings of exactly 32 bytes. `id` (message correlation) is a **22-character unpadded base64url** encoding
  of 16 random bytes. Decoders reject non-canonical encodings (non-zero unused trailing bits).
- The client generates the pairing secret; the server generates `transferId` and `resumeToken`. No identifier is
  sequential.
- Possession of the pairing secret is never proven to the server. It is bound into end-to-end key derivation and
  confirmed by end-to-end MACs and the user-compared safety code.

## 2. Invitation format (implemented)

```
https://<app-origin>/#/join/<transferId>.<pairingSecret>
```

- The secret lives only in the URL **fragment**. Fragments are not sent in HTTP requests, `Referer` headers, or logs.
- `transferId` (43 chars) is issued by the signaling service in `session.created`; `pairingSecret` (43 chars) is
  generated in the browser with `crypto.getRandomValues(new Uint8Array(32))`.
- On load, the receiver validates the canonical fragment shape (`/^#\/join\/([A-Za-z0-9_-]{43})\.([A-Za-z0-9_-]{43})$/`
  plus canonical decoding), holds both values in memory, and removes the fragment with
  `history.replaceState(null, '', pathname + search)` before any network request or diagnostics.
- Query parameters are never accepted as invitation material. Malformed or non-canonical fragments are rejected; the
  page must not echo rejected secret material.
- The pairing secret is never written to storage, logs, crash reports, analytics, or signaling messages.

## 3. Signaling plane

### 3.1 Transport and limits

| Property | v1 rule |
| --- | --- |
| Endpoint | `GET /ws` (WebSocket upgrade) on the app origin; `wss://` in production. Caddy proxies to `signaling:8080`. |
| Origin | Exactly one `Origin` header matching the canonical allowlist. Missing/multiple/unknown origins get HTTP `403 ORIGIN_NOT_ALLOWED` before upgrade. Non-browser clients without `Origin` are not offered an upgrade in Day 1 and must follow the same origin policy defined by the Day 2 runtime. |
| Framing | Text frames only, UTF-8 JSON. Binary frames close with `1003`. |
| Message size | 65,536 bytes maximum serialized UTF-8, enforced **before** JSON parsing. Oversize → `MESSAGE_TOO_LARGE` then close `1009`. |
| JSON | Single object per message; max nesting depth 8; duplicate keys rejected; integers must be exact JSON numbers within stated ranges. |
| Heartbeat | RFC 6455 ping every 30 s; connection closed if no pong/frame within 75 s. Application `ping`/`pong` is also available, rate-limited. |
| Reconnect | Per-participant `resumeToken` (in-memory only) reattaches a dropped connection to the same slot during a 30 s grace window. |
| Rate limits | Planned defaults in [Signaling v1 §7](protocols/SIGNALING_V1.md#7-rate-limits-and-abuse-controls). |

### 3.2 Envelope

```json
{
  "v": 1,
  "type": "signal.offer",
  "id": "5Gm3xQ0m7b1V9yq2Zk8cLg",
  "transferId": "9dR2m1x8oQ4bK7pZ3nV6sT0wY5aC2eF8gH1jL4uM7qA",
  "payload": { "description": { "type": "offer", "sdp": "v=0\r\n..." } }
}
```

- `v`: protocol version (`1`).
- `type`: message type from the tables below.
- `id`: correlation identifier; client requests use a fresh 16-byte random value; relays and server notices use a
  server-generated `id`; an `error` processing a parseable client message echoes that message's `id`, otherwise uses a
  fresh server `id`.
- `transferId`: required for every room-scoped message; omitted for `session.create`, `ping`/`pong`, and `error` when no
  room context exists. Supplying it where forbidden is `INVALID_MESSAGE`.
- `payload`: JSON object (may be empty `{}`).

Server identity rules: the server derives participant identity and role exclusively from the authenticated connection
slot. Client-supplied roles, sender IDs, or membership claims are rejected as unknown fields and never trusted.

### 3.3 Signaling messages

Client → server:

| Type | `transferId` | Payload | Legal when |
| --- | --- | --- | --- |
| `session.create` | omitted | `{}` | Connection owns no room/room slot. Server creates room; caller becomes `sender`; state `WAITING_FOR_PEER`. |
| `session.join` | required | `{}` | Room is `WAITING_FOR_PEER` with no receiver slot bound. Occupied, negotiating, completed, closed, or expired rooms return `ROOM_FULL`, `ROOM_CLOSED`, or `ROOM_EXPIRED` without mutating room state. Caller becomes `receiver`; state `PAIRED`. Reconnecting to an existing slot uses `session.resume`, never `session.join`. |
| `session.resume` | required | `{ "resumeToken": "<43>" }` | Caller's slot is disconnected within its 30 s reconnect grace; token hash must match a participant slot. Live slots are never replaced (`ALREADY_IN_ROOM`). Rebinds the slot; state unchanged. |
| `signal.offer` | required | `{ "description": { "type": "offer", "sdp": "<≤ 16384 bytes>" } }` | Caller is the `sender` member; room is `PAIRED`; no offer currently pending. Moves room to `NEGOTIATING`. |
| `signal.answer` | required | `{ "description": { "type": "answer", "sdp": "<≤ 16384 bytes>" } }` | Caller is the `receiver` member; room is `NEGOTIATING` with a pending offer. Moves room to `SIGNALING_COMPLETE`. |
| `signal.ice` | required | `{ "candidate": { "candidate": "<0..1024 bytes>", "sdpMid": "<≤ 64 or null>", "sdpMLineIndex": <0..255 or null>, "usernameFragment": "<≤ 256 or null>" } }` | Caller is a member; room is `NEGOTIATING` or `SIGNALING_COMPLETE`; at most 64 candidate messages per direction. |
| `turn.credentials.request` | required | `{}` | Caller is a member; room is `PAIRED`, `NEGOTIATING`, or `SIGNALING_COMPLETE`; within issuance rate limit. |
| `session.leave` | required | `{ "reason": "user_leave" \| "transfer_done" \| "error" }` | Caller is a member. Idempotent close of the room for both participants. |
| `ping` | omitted | `{ "nonce": "<1..32 base64url chars>" }` | Any time. Server replies `pong` echoing `nonce`. |

Server → client:

| Type | Payload (summary; exact schemas in [Signaling v1](protocols/SIGNALING_V1.md)) |
| --- | --- |
| `session.created` | `{ role: "sender", state: "WAITING_FOR_PEER", expiresAt, resumeToken, signalingVersion: 1 }` |
| `session.joined` | `{ role: "receiver", state: "PAIRED", expiresAt, resumeToken, peerPresent: true }` |
| `session.resumed` | `{ role, state, expiresAt, peerPresent }` |
| `peer.joined` | `{ role: "receiver", state: "PAIRED" }` (sent to the sender) |
| `peer.presence` | `{ role, present: <bool> }` on peer disconnect/resume |
| `signal.offer` / `signal.answer` | Relayed `payload` unchanged; sender authority is the connection's room role, not the payload. |
| `signal.ice` | Relayed `payload` unchanged. |
| `turn.credentials` | `{ ttlSeconds, iceServers: [ { urls: ["stun:..."] }, { urls: ["turn:...:3478?transport=udp"], username, credential } ] }` |
| `session.closed` | `{ reason: "peer_left" \| "peer_timeout" \| "expired" \| "server_shutdown" \| "protocol_error", message }` |
| `pong` | `{ nonce }` (echo) |
| `error` | `{ code, message }` — stable codes, safe text (correlation carried by envelope `id`) |

`turn.credentials` is never issued to non-members. The TURN shared secret never leaves the signaling service; credentials
follow coturn's `use-auth-secret` (TURN REST) format: `username = "<unix-expiry>:<random>"`, `credential =
base64(HMAC-SHA-1(sharedSecret, username))`, lifetime default 600 s. (TURN REST HMAC-SHA-1 is required by coturn's
ephemeral credential mechanism; it is not used for application E2EE.)

### 3.4 Server room projection states

The server projects only what signaling can observe:

```
WAITING_FOR_PEER ──join──▶ PAIRED ──valid offer──▶ NEGOTIATING ──valid answer──▶ SIGNALING_COMPLETE
       │                     │                          │                             │
       └─────────────────────┴──── leave / TTL / fatal error / resume grace timeout ──┴──▶ CLOSING ──▶ CLOSED
                                                                                         TTL expiry ──▶ EXPIRED
```

- `SIGNALING_COMPLETE` deliberately does **not** mean "connected", "ready", or "transferring". The server cannot see
  the DataChannel or the E2EE handshake. Clients alone own `AUTHENTICATING`, `READY`, `TRANSFERRING`, `PAUSED`, and all
  transfer states ([SESSION_STATE_MACHINE.md](architecture/SESSION_STATE_MACHINE.md)).
- Disconnect of one member marks the slot absent, notifies the peer with `peer.presence`, and starts a 30 s reconnect
  grace (bounded by room TTL). Resume within grace restores the slot and sends `peer.presence { present: true }`.
  Otherwise the room closes and the remaining member receives `session.closed { reason: "peer_timeout" }`.
- TTL (`expiresAt`, default 900 s after creation) is absolute and server-authoritative. Idle rooms with no WebSocket
  activity for 300 s also expire. A background sweeper removes expired rooms.
- Rooms and resumability are process-local and in-memory ([ADR 0003](adr/0003-in-memory-ephemeral-sessions.md)).

### 3.5 Error codes and close codes

Signaling `error.payload.code` values: `INVALID_MESSAGE`, `UNSUPPORTED_VERSION`, `UNKNOWN_TYPE`, `INVALID_PAYLOAD`,
`MESSAGE_TOO_LARGE`, `RATE_LIMITED`, `ROOM_NOT_FOUND`, `ROOM_FULL`, `ROOM_EXPIRED`, `ROOM_CLOSED`, `NOT_A_MEMBER`,
`ALREADY_IN_ROOM`, `ILLEGAL_STATE`, `TURN_UNAVAILABLE`, `SERVER_DRAINING`, `INTERNAL_ERROR`.

WebSocket close codes: `1000` normal, `1001` going away, `1003` unsupported data, `1008` policy violation (e.g., slow consumer / abusive flood), `1009`
message too big, `1011` internal error, `1013` try again later (draining), `4002`
session expired/closed, `4003` rate limited, `4004` protocol violation. (RFC 6455 reserved code `1004` is never sent.)
Close reasons are short stable codes only.

HTTP surface codes implemented on Day 1: `NOT_FOUND` (404), `METHOD_NOT_ALLOWED` (405), `ORIGIN_NOT_ALLOWED` (403 on
`/ws`), `INVALID_REQUEST` (400 for query strings on `/ws`), `NOT_IMPLEMENTED` (501 on `/ws`), `INTERNAL_ERROR` (500
JSON encoding fallback).

## 4. Data plane

### 4.1 Channel and phases

- One DataChannel labeled **`peerdrop-transfer-v1`**, created by the sender with `{ ordered: true }` (no
  `maxRetransmits`, no `maxPacketLifeTime`); the receiver accepts only the `ondatachannel` event with exactly that label
  and closes any other channel. `binaryType = "arraybuffer"`.
- Phases: (1) channel open → plaintext `handshake.hello` / `handshake.confirm`; (2) user safety-code confirmation over
  encrypted `verify.confirm`; (3) encrypted `manifest.propose` → `manifest.accept`/`reject`; (4) encrypted chunks with
  backpressure; (5) receiver `transfer.complete` → sender `COMPLETED`; (6) cleanup.
- No file metadata or chunks are sent before both sides are in `READY` (handshake verified, peer MAC verified, local user
  confirmed, peer's authenticated `verify.confirm` received).

### 4.2 Handshake (summary)

Exact canonical encoding, labels, and test-vector obligations are in [CRYPTOGRAPHY.md](security/CRYPTOGRAPHY.md); wire
messages are in [DataChannel v1](protocols/DATA_CHANNEL_V1.md).

1. Each peer generates an ephemeral ECDH P-256 key pair (non-extractable private key) and a 32-byte random nonce, then
   sends `handshake.hello { v:1, type:"handshake.hello", role, publicKey (raw 65-byte point), nonce }` as a text frame
   (≤ 1024 bytes). Role must equal the signaling-assigned role.
2. `transcriptHash = SHA-256(LP("peerdrop/v1/transcript") || LP("P256-HKDF-SHA256-AES256GCM") || LP(transferIdBytes) ||
   LP("sender") || LP(senderPublicKey) || LP(senderNonce) || LP("receiver") || LP(receiverPublicKey) ||
   LP(receiverNonce))`, where `LP(x) = uint32_be(len(x)) || x`.
3. `pairingSalt = SHA-256("peerdrop/v1/pairing-salt" || pairingSecretBytes || transferIdBytes)`.
4. HKDF-SHA-256 with `salt = pairingSalt`, `IKM = Z = ECDH(myPrivate, peerPublic)`, and `info = label || transcriptHash`
   derives: `k_s2r`, `k_r2s` (32-byte AES-256-GCM keys), `nonce_s2r`, `nonce_r2s` (8-byte nonce prefixes),
   `k_confirm_s`, `k_confirm_r` (HMAC-SHA-256 keys), and `k_safety` (32-byte safety-code seed).
5. Each side sends `handshake.confirm { v:1, type:"handshake.confirm", mac }` where `mac =
   HMAC-SHA-256(k_confirm_<role>, transcriptHash)`. A missing, malformed, or mismatching MAC aborts immediately; no
   plaintext or ciphertext is accepted afterwards.
6. Both sides derive the same 16-digit safety code in four 4-digit groups from `k_safety` via rejection-sampled
   HMAC-SHA-256 blocks (uniform, 53.15 bits). Users compare the code over a trusted channel and explicitly confirm.
   Confirmation is sent as encrypted `verify.confirm`; `verify.abort`/disconnect fails the session. Any mismatch or abort
   closes the channel and drops all key material.
7. Every key context is per session and per DataChannel. After a channel close, reconnection, or ICE restart, v1
   requires a new session and a fresh handshake with new ephemeral keys and nonces.

### 4.3 Binary frame layout

All post-handshake DataChannel traffic (control messages and file chunks) uses one binary frame. Header = 52 bytes:

| Offset | Size | Field | Rules |
| --- | --- | --- | --- |
| 0 | 1 | `version` | `0x01`; anything else rejected. |
| 1 | 1 | `frameType` | `0x01` CONTROL_JSON, `0x02` FILE_CHUNK. |
| 2 | 2 | `flags` | Must be `0x0000`. |
| 4 | 4 | `seq` | Per-direction frame counter; starts at 0 on the first encrypted frame, +1 per frame, never reused or reset. |
| 8 | 4 | `payloadLen` | Ciphertext length including the 16-byte GCM tag. CONTROL_JSON: `17..16400` (plaintext 1..16384). FILE_CHUNK: `17..65552` (plaintext 1..65536). |
| 12 | 32 | `transferId` | Raw 32 bytes decoded from the invitation/session `transferId`. |
| 44 | 4 | `fileIndex` | `0xFFFFFFFF` for CONTROL_JSON; otherwise `0..files-1`. |
| 48 | 4 | `chunkIndex` | `0` for CONTROL_JSON; otherwise `0..chunkCount-1` for that file. |
| 52 | `payloadLen` | `ciphertext` | AES-256-GCM output: ciphertext concatenated with the 16-byte authentication tag. |

- **Nonce:** `nonce = noncePrefix(8 bytes for the sending direction) || uint32_be(seq)`. The 96-bit nonce is never
  transmitted. Sender and receiver keep independent counters; the receiver requires `header.seq` to equal its expected
  counter before decrypting and treats any mismatch as fatal.
- **AAD:** the 52-byte header exactly as transmitted. Header fields are therefore authenticated.
- **Validation order:** minimum length → version → type → flags → `payloadLen` bound → exact total length (no trailing
  bytes) → `transferId` match → `seq` match → per-type `fileIndex`/`chunkIndex` rules → AES-GCM decrypt/verify → JSON or
  chunk validation. Any failure is fatal to the transfer/session: send `transfer.error` only if the channel and keys are
  still trustworthy, then close; never skip, retry with another key, or accept plaintext.
- **Counter exhaustion:** values `0..0xFFFFFFFE` are usable; when the next counter would be `0xFFFFFFFF` the session
  must terminate. There is no rekey in v1.
- **Frame rate:** each frame consumes one counter; a 64 KiB chunk uses one frame. A direction can carry at most
  4,294,967,295 frames per session key context.

### 4.4 Encrypted control messages and manifest

Control plaintext (AES-GCM-decrypted, UTF-8 JSON, ≤ 16,384 bytes) uses `{ "v": 1, "type": "...", "payload": { ... } }`:

| Type | Sender | Payload and validation |
| --- | --- | --- |
| `verify.confirm` | Both | `{}`. Only after verifying peer `handshake.confirm`. |
| `verify.abort` | Both | `{ "code": "USER_ABORT" }`. Terminal; no manifest accepted afterwards. |
| `manifest.propose` | Sender only | `{ transferId, chunkSize: 65536, totalBytes, files: [ { index, name, sizeBytes, mimeType, chunkCount, digest? } ] }`. 1–64 files; each `sizeBytes` 0..10,737,418,240; `totalBytes` = sum and ≤ 10,737,418,240; `chunkSize` must be 65536; `chunkCount = sizeBytes == 0 ? 0 : ceil(sizeBytes / 65536)`; `name` 1..255 UTF-8 bytes after sanitization, no control characters, path separators, NUL, `.` or `..`; `mimeType` hint ≤ 127 ASCII bytes or omitted. `digest` is required for files ≤ 67,108,864 bytes (64 MiB) as `{ "alg": "SHA-256", "value": "<b64url 32 bytes>" }` over the exact source bytes, and must be omitted above that threshold. Only one proposal per session; chunks before acceptance are a protocol violation. |
| `manifest.accept` | Receiver only | `{ transferId }`. Sent only after local user acceptance; starts the transfer. |
| `manifest.reject` | Receiver only | `{ transferId, code: "USER_REJECTED" }`. Terminal for the transfer; no chunks follow. |
| `file.complete` | Receiver | `{ transferId, fileIndex, bytesReceived, digestVerified }` sent after the last chunk of the file is authenticated and the destination writer is finalized. `digestVerified` must be `true` when the manifest carried a digest, otherwise `false`. |
| `transfer.complete` | Receiver | `{ transferId, totalBytes, files: [ { index, bytesReceived, digestVerified } ] }` after all files finalize. Sender shows `COMPLETED` only after verifying this message against its manifest. |
| `transfer.cancel` | Both | `{ transferId, code: "USER_CANCELLED" \| "WRITE_FAILED" \| "PROTOCOL_ERROR" \| "AUTH_FAILED" \| "TIMEOUT" }`. Idempotent terminal event for the transfer. |
| `transfer.error` | Both | `{ transferId, code: <same enum>, fileIndex? }`. Terminal; closes the transfer attempt. |

Chunk payloads are raw file bytes (no JSON). Sender and receiver enforce: file order `0..n-1`; chunk order
`0..chunkCount-1`; plaintext length `min(65536, sizeBytes - chunkIndex*65536)`; zero-length files send no chunks; no
extra bytes after the final chunk of a file or after all files. `sizeBytes` is a claim until the receiver verifies the
actual authenticated byte count.

Whole-file digest scope: Web Crypto exposes SHA-256 only over complete buffers. Files ≤ 64 MiB are digest-verified over
the assembled verified plaintext (bounded buffering allowed up to that threshold). Larger files rely on per-chunk AEAD,
exact byte counts, sequence enforcement, and writer finalization; the UI must not claim whole-file digest verification
for them. See [ADR 0005](adr/0005-pairing-e2ee-protocol.md).

### 4.5 Backpressure, cancellation, and recovery

- Sender maintains a single controlled loop. Before reading and sending the next chunk it waits until
  `dataChannel.bufferedAmount <= HIGH_WATER_MARK` (planned default 1,048,576 bytes); `bufferedAmountLowThreshold` is set
  to `LOW_WATER_MARK` (planned default 262,144 bytes) and `bufferedamountlow` only wakes the wait loop, which re-checks
  `bufferedAmount`. At most one chunk is read/encrypted/in flight at a time. Queue sizes are bounded; the channel never
  buffers unbounded data from the file.
- On cancel, error, channel close, or timeout, the loop stops immediately, pending waiters are rejected, buffers and
  keys are dropped, object URLs are revoked, writers are aborted, and cleanup is idempotent.
- **No resumability in v1.** A disconnect, reload, or failed transfer ends the attempt. Recovery means starting a new
  session (new `transferId`, new handshake) and sending again from byte 0. "Resume" in this specification refers only
  to reattaching a dropped signaling WebSocket within the server's in-memory grace window.

## 5. Versioning and compatibility

- `v: 1` gates the entire JSON envelope, DataChannel control messages, handshake messages, and binary frame version.
- Unknown or missing versions → `UNSUPPORTED_VERSION` (signaling) or immediate handshake abort (DataChannel). No
  negotiation or downgrade exists in v1.
- Unknown message types, fields, flags, or enum values are rejected. Because unknown fields are rejected, adding a field
  is a breaking change and requires a new version.
- Cipher suite string `P256-HKDF-SHA256-AES256GCM` is bound into the transcript; any future suite is a new protocol
  version with an explicit negotiation that cannot downgrade to v1 silently.
- Changing a base image, wire format, canonical encoding, label, or limit requires updating this spec, affected docs,
  and fixtures/tests in the same change. See [protocols/VERSIONING.md](protocols/VERSIONING.md).

## 6. Implementation status matrix

| Area | Specification | Implementation |
| --- | --- | --- |
| Invitation fragment codec, canonical base64url, memory-only secret handling | §2 | **Implemented** (`apps/web/src/features/pairing/invitation.ts`) + tests; not yet wired to a join route. |
| Client session state table | [State machine](architecture/SESSION_STATE_MACHINE.md) | **Implemented** as pure transition module + tests; not wired to network. |
| Browser capability detection | [PRD](PRD.md), [UI design system](UI_DESIGN_SYSTEM.md) | **Implemented** + tests. |
| HTTP surface `/healthz`, `/readyz`, origin check on `/ws`, 501 fallback | §3.5 | **Implemented** in Go + tests. |
| WebSocket upgrade, rooms, signaling messages, rate limits | §3 | **Not implemented** (Day 2). |
| TURN credential issuance | §3.3 | **Not implemented** (Day 2; coturn shared-secret auth is configured). |
| WebRTC negotiation, DataChannel framing, handshake, safety code | §4.1–4.2, §4.3 | **Not implemented** (Day 3). |
| Manifest consent, chunk streaming, backpressure, verification, cancel | §4.4–4.5 | **Not implemented** (Day 4). |
