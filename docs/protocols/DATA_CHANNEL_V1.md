# DataChannel Protocol v1 — Detailed Reference

- **Status:** Design target for Days 3–4. No part of this protocol is implemented in Day 1.
- **Parent documents:** [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) §4 · [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md) · [SESSION_STATE_MACHINE.md](../architecture/SESSION_STATE_MACHINE.md)

## 1. Channel setup

- The **sender** creates one `RTCDataChannel` with label `peerdrop-transfer-v1` and options `{ ordered: true }`. No
  `maxRetransmits`, `maxPacketLifeTime`, or `negotiated` option is set.
- The **receiver** accepts only the first `ondatachannel` event whose label is exactly `peerdrop-transfer-v1`; any other
  channel is closed immediately and ignored.
- Both sides set `binaryType = "arraybuffer"` and `bufferedAmountLowThreshold` to the low-water mark (planned default
  262,144 bytes).
- If the channel closes before the handshake finishes, the session fails (`FAILED`). A closed channel never
  auto-reconnects the transfer; recovery is a new session and a new handshake.
- Message types by phase: handshake messages are **text** frames containing bounded UTF-8 JSON; all post-handshake
  traffic is **binary** frames. A text frame after the handshake is complete, or a binary frame before it, is a fatal
  protocol error.

## 2. Handshake timeout and ordering

- Both peers generate their ephemeral ECDH P-256 key pair and 32-byte nonce when the channel opens, and send
  `handshake.hello` immediately.
- `handshake.hello` max size: 1,024 UTF-8 bytes. Reject wrong `v`, unknown fields, role mismatch with the
  signaling-assigned role, non-canonical base64url, non-65-byte key, or key whose first byte is not `0x04` / point is not
  on P-256 (import must fail). Reject a second hello.
- After sending its hello and receiving a valid peer hello, each peer computes `Z`, the transcript, derived keys, its own
  confirmation MAC, and sends `handshake.confirm` (max 512 bytes). It verifies the peer's MAC in constant time
  (`crypto.subtle.verify` with HMAC-SHA-256).
- Handshake must complete within **15 seconds** of channel open on both sides; otherwise both close the channel and fail
  (`HANDSHAKE_TIMEOUT`). A mismatching or malformed confirm aborts immediately (`HANDSHAKE_FAILED`); optionally send a
  plaintext `handshake.abort` text frame first (best effort, no sensitive detail).
- After MAC verification, no plaintext frames are accepted in either direction. Remaining confirmation is exchanged only
  through encrypted `verify.confirm` messages. The DataChannel stays open while users compare the safety code.

### 2.1 Handshake messages (text frames, plaintext)

```json
{
  "v": 1,
  "type": "handshake.hello",
  "role": "sender",
  "publicKey": "<base64url of 65-byte uncompressed P-256 point>",
  "nonce": "<base64url of 32 random bytes>"
}
```

```json
{ "v": 1, "type": "handshake.confirm", "mac": "<base64url of 32-byte HMAC-SHA-256>" }
```

```json
{ "v": 1, "type": "handshake.abort" }
```

- `role` is `sender` for the room creator and `receiver` for the joiner; each side sends its own role. The transcript
  orders the keys as sender first, receiver second regardless of arrival order.
- `publicKey` and `nonce` are validated for canonical base64url and exact decoded lengths (65 and 32 bytes).
- The transcript, key schedule, MAC inputs, and safety-code derivation are specified in
  [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md).

## 3. Safety-code confirmation

1. Both peers display the same 16-digit code as four groups of four digits (`XXXX XXXX XXXX XXXX`) derived from
   `k_safety` (see [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md) §8) and instruct users to compare it over a trusted
   channel or in person.
2. Each user explicitly chooses **Codes match** or **Abort**. Nothing is auto-confirmed.
3. **Codes match** sends the encrypted control message `verify.confirm` (`{}`). **Abort** sends encrypted `verify.abort`
   (`{ "code": "USER_ABORT" }`), then closes the channel; session state → `CANCELLED` (reason code
   `VERIFICATION_ABORTED`).
4. A peer enters `READY` only when all are true: peer `handshake.confirm` verified, local user confirmed, peer's
   authenticated `verify.confirm` received. Any mismatch, abort, channel close, or protocol violation before `READY`
   makes the session `FAILED`/`CANCELLED` and discards keys.
5. No manifest, consent, or chunk traffic is accepted before the receiver also considers itself `READY`; control
   messages are only accepted in legal states (§6.2).

## 4. Binary frame

Every post-handshake DataChannel message is one binary frame:

```
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+---------------+---------------+-------------------------------+
|   version(1)  |  frameType(1)|            flags(2)           |
+---------------+---------------+-------------------------------+
|                           seq(4)                              |
+---------------+---------------+-------------------------------+
|                        payloadLen(4)                          |
+---------------------------------------------------------------+
|                     transferId (32 bytes)                     |
|                                                               |
+---------------+---------------+-------------------------------+
|                         fileIndex(4)                          |
+---------------+---------------+-------------------------------+
|                        chunkIndex(4)                          |
+---------------+---------------+-------------------------------+
|                 ciphertext (payloadLen bytes)                 |
+---------------------------------------------------------------+
```

| Field | Offset | Size | Rule |
| --- | --- | --- | --- |
| `version` | 0 | 1 | `0x01` |
| `frameType` | 1 | 1 | `0x01` CONTROL_JSON, `0x02` FILE_CHUNK |
| `flags` | 2 | 2 | `0x0000` only; any set bit is fatal |
| `seq` | 4 | 4 | Per-direction frame counter; first encrypted frame = 0, `+1` each frame; equals the 32-bit nonce suffix |
| `payloadLen` | 8 | 4 | Ciphertext length including the 16-byte GCM tag. CONTROL_JSON plaintext 1..16,384 → `17..16,400`; FILE_CHUNK plaintext 1..65,536 → `17..65,552` |
| `transferId` | 12 | 32 | Raw 32-byte transfer identifier; must match the session |
| `fileIndex` | 44 | 4 | CONTROL_JSON: `0xFFFFFFFF`; FILE_CHUNK: `0..files-1` |
| `chunkIndex` | 48 | 4 | CONTROL_JSON: `0`; FILE_CHUNK: `0..chunkCount-1` |
| `ciphertext` | 52 | `payloadLen` | AES-256-GCM ciphertext followed by the 16-byte tag |

- **Total frame size:** 52 + `payloadLen`; max CONTROL_JSON 16,452 bytes; max FILE_CHUNK 65,604 bytes. A frame with
  trailing bytes after `52 + payloadLen` is rejected. The receive path must avoid copying where practical and must not
  allocate from `payloadLen` before checking it against the configured maximum and the received byte length.
- **AAD:** the exact 52 header bytes. **Nonce:** `noncePrefix[8] || uint32_be(seq)`, where the prefix belongs to the
  sending direction's derived key (sender→receiver frames use `nonce_s2r`, receiver→sender use `nonce_r2s`).
- **Key selection:** receiving a frame from the peer uses the decrypt key for that peer's direction; a peer never
  decrypts its own frames.
- **Counter discipline:** the sender increments after sealing; if the next counter value would be `0xFFFFFFFF`, the
  session must terminate before sealing. The receiver keeps an expected counter per direction, requires
  `seq == expected`, and increments only after successful authentication. Because the DataChannel is ordered and
  reliable, any gap or duplicate is a protocol error and aborts the session.

### 4.1 Receive algorithm (normative)

1. Require binary frame, length ≥ 69 bytes (52 header + 17 minimum payload), ≤ 65,604 bytes.
2. Parse header big-endian; check `version == 1`, known `frameType`, `flags == 0`.
3. Check `payloadLen` within the range for the frame type and `52 + payloadLen == frame.byteLength` exactly.
4. Check `transferId` equals the session's raw transfer ID.
5. Check `fileIndex`/`chunkIndex` shape for the type (control vs chunk).
6. Check `seq == expectedSeq[direction]`.
7. Decrypt with AES-256-GCM (key for the peer's direction, nonce, AAD = header). Authentication failure is fatal: no
   fallback, no plaintext, no retry.
8. Only after successful authentication: apply per-type validation (UTF-8 JSON schema for control; chunk ordering/length
   for file data); increment `expectedSeq[direction]`.
9. Enforce state legality (e.g., chunks before `manifest.accept` are fatal).

## 5. Control messages

Plaintext inside CONTROL_JSON: UTF-8 JSON, 1..16,384 bytes, envelope `{ "v": 1, "type": "...", "payload": { ... } }` with
strict schema (unknown fields rejected). Maximum nesting depth 6.

| Type | Legal sender(s) | Legal client state | Payload |
| --- | --- | --- | --- |
| `verify.confirm` | Both | `AUTHENTICATING` (after MAC verified) | `{}` |
| `verify.abort` | Both | `AUTHENTICATING` | `{ "code": "USER_ABORT" }` |
| `manifest.propose` | Sender | `READY` | `{ "transferId": "<43>", "chunkSize": 65536, "totalBytes": <int>, "files": [ <ManifestFile> ] }` |
| `manifest.accept` | Receiver | `READY` after a valid proposal | `{ "transferId": "<43>" }` |
| `manifest.reject` | Receiver | `READY` after a valid proposal | `{ "transferId": "<43>", "code": "USER_REJECTED" }` |
| `file.complete` | Receiver | `TRANSFERRING` after the last chunk of that file was authenticated and finalized | `{ "transferId", "fileIndex", "bytesReceived", "digestVerified" }` |
| `transfer.complete` | Receiver | `TRANSFERRING` after all files finalized | `{ "transferId", "totalBytes", "files": [ { "index", "bytesReceived", "digestVerified" } ] }` |
| `transfer.cancel` | Both | `READY` (proposal cancel), `TRANSFERRING`, `PAUSED` | `{ "transferId", "code": "USER_CANCELLED" \| "WRITE_FAILED" \| "PROTOCOL_ERROR" \| "AUTH_FAILED" \| "TIMEOUT" }` |
| `transfer.error` | Both | `TRANSFERRING`, `PAUSED` | `{ "transferId", "code": <enum above>, "fileIndex"?: <int> }` |

`<ManifestFile>`:

```json
{
  "index": 0,
  "name": "quarterly-report.pdf",
  "sizeBytes": 1048576,
  "mimeType": "application/pdf",
  "chunkCount": 16,
  "digest": { "alg": "SHA-256", "value": "<43-char base64url of 32-byte SHA-256>" }
}
```

| Field | Rule |
| --- | --- |
| `transferId` in control payload | Must equal the session `transferId` (43-char canonical). |
| `chunkSize` | Exactly `65536` in v1. |
| `files` length | 1..64. `index` values must be `0..n-1` in order, no gaps/duplicates. |
| `name` | 1..255 UTF-8 bytes after sanitization; must not contain C0/C1 control characters, `/`, `\`, NUL, or unpaired surrogates; must not be `.` or `..`; must not end with space or dot. Treat as untrusted display text; render as text only (never HTML), and use as a save-name suggestion only after the save layer applies its own filesystem-safe rules and duplicate-name handling. |
| `sizeBytes` | Integer 0..10,737,418,240 (10 GiB). |
| `totalBytes` | Integer equal to the sum of `sizeBytes`, ≤ 10,737,418,240. |
| `chunkCount` | `sizeBytes == 0 ? 0 : ceil(sizeBytes / 65536)`. Zero-length files carry no chunks. |
| `mimeType` | Optional ASCII hint 0..127 bytes matching `type/subtype` syntax without parameters; never used for security decisions or inline rendering. |
| `digest` | Required when `sizeBytes <= 67,108,864` (64 MiB); must be absent above that. `alg` exactly `"SHA-256"`; `value` is the canonical base64url SHA-256 over the exact source bytes. |
| Duplicates | A second proposal, accept, reject, or completion in the same session is a protocol error. |

`totalBytes == 0` (only empty files) is valid: after acceptance the receiver finalizes empty files and sends
`file.complete` entries (`bytesReceived: 0`, `digestVerified: true` since empty-file SHA-256 is always in scope) and
`transfer.complete`.

## 6. Chunk streaming

- Sender sends files in manifest order (`fileIndex` ascending), chunks in order (`chunkIndex` ascending). Zero-length
  files produce no FILE_CHUNK frames.
- Plaintext length of chunk `i` of file with size `S`: `min(65536, S - i*65536)`, always ≥ 1. Any other length, any
  chunk beyond `chunkCount`, any chunk for a file already completed, or any chunk arriving before `manifest.accept` is a
  fatal protocol error.
- Receiver authenticates the frame, verifies length/order, writes bytes to the destination, and tracks
  `bytesReceived`. It never trusts `sizeBytes` over actual bytes: on final chunk, `bytesReceived` must equal `sizeBytes`;
  if a final chunk would push `bytesReceived > sizeBytes`, abort.
- Receiver finalizes the file writer (close/flush). If the manifest carried a digest, the receiver verifies SHA-256 over
  the assembled verified plaintext and requires equality; a mismatch → `transfer.error { code: "AUTH_FAILED" }`, discard
  output where possible, never show completed. For files > 64 MiB, `digestVerified` is `false` and the UI must describe
  the result as authenticated per chunk and length-verified, not whole-file-digest-verified.
- `file.complete` is sent only after the last chunk of that file is authenticated, the byte count matches, the digest
  check (when applicable) passes, and the writer finalization succeeds.
- `transfer.complete` is sent only after all files are finalized. The sender verifies it matches the manifest exactly
  (every index/byte count/digestVerified expectation) before showing `COMPLETED`. If it does not match → `FAILED`.
- No auto-open, preview, or execution of received files. Save suggestions are sanitized by the save layer.

## 7. Backpressure algorithm

```
HIGH_WATER_MARK = 1_048_576     // bytes bufferedAmount; planned tunable default
LOW_WATER_MARK  =   262_144     // dataChannel.bufferedAmountLowThreshold

async function sendChunks(channel, frames):
  for frame in frames:                       # single bounded iterator, one frame in flight
    await waitForCapacity(channel)           # resolves when bufferedAmount <= HIGH_WATER_MARK
    channel.send(frame)                      # frame already encrypted with next counter

function waitForCapacity(channel):
  if channel.readyState != "open": reject(CHANNEL_CLOSED)
  if channel.bufferedAmount <= HIGH_WATER_MARK: return resolved
  return promise resolved by channel "bufferedamountlow" event, which re-checks bufferedAmount
         (bufferedamountlow is only a wake-up signal, not proof that a full chunk fits)

on close / error / cancel:
  mark aborted, reject pending waiters, stop reading/encrypting/sending, drop buffers and keys
```

- At most one chunk is read from disk, encrypted, and queued at a time. The application never accumulates an unbounded
  chunk array.
- If `bufferedAmount` stays above the high-water mark and no `bufferedamountlow` event arrives before a cancellation or
  channel closure, the transfer aborts cleanly.
- Tests must prove bounded memory with a throttled/slow receiver and must verify that every `channel.send` is preceded
  by a capacity check.

## 8. Cancellation, errors, and cleanup

- Either peer may send `transfer.cancel` (user cancel) or `transfer.error` (write failure, protocol error, auth failure,
  timeout). On receipt, stop all scheduling/reading/writing, abort writers, discard unverified output, and transition to
  `CANCELLED` or `FAILED`. Cancellation is idempotent and terminal for the transfer attempt.
- On `manifest.reject`, no chunks are ever sent; the nested transfer transitions to `REJECTED` and the client session
  transitions to `CANCELLED` (terminal for the attempt).
- Cleanup (idempotent, safe after partial initialization): stop sender loop, reject waiters; close DataChannel and
  RTCPeerConnection; clear timers/listeners/AbortControllers/workers; close or abort writers; revoke object URLs; drop
  key references and byte buffers (best-effort fill with zero for mutable byte arrays); notify signaling via
  `session.leave` when the socket is alive; rely on server TTL otherwise.
- JavaScript cannot guarantee physical memory zeroization. Docs and UI must not overstate erasure guarantees.

## 9. Required tests before this protocol is claimed implemented

1. Handshake golden vectors and canonical transcript tests shared with [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md)
   (P-256 ECDH known-answer test, HKDF labels, confirmation MACs, safety-code rejection sampling including a discarded
   block).
2. Mismatched role/nonce/key/MAC, truncated or oversized hello, duplicate hello, timeout, and abort paths.
3. Frame parser tests: truncated header, oversized/zero `payloadLen`, trailing bytes, unknown version/type/flags, wrong
   `transferId`, wrong `seq`, modified AAD, modified ciphertext/tag, nonce-counter overflow.
4. Manifest validation: empty file list, too many files, unsupported chunk size, wrong `chunkCount`, invalid names
   (control characters, separators, `.`/`..`, overlong UTF-8), digest required/forbidden thresholds, total overflow.
5. State violations: chunks before accept, duplicate chunks, out-of-order chunks/files, wrong chunk length, extra bytes,
   control frames after completion, second proposal.
6. Backpressure with a slow consumer (bounded `bufferedAmount`, no unbounded application queue), cancellation at every
   phase, write failure, digest mismatch, channel close mid-transfer.
7. Real two-context Playwright E2E: byte-identical single/multi-file transfer with SHA-256 comparison, safety-code
   confirmation, rejection, cancellation, and no server-side file artifact.
