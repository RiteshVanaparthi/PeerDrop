# Cryptographic Design — PeerDrop v1

- **Status:** Specified design for Days 3–4. **Not implemented and not independently audited.** No cryptography code
  exists in Day 1 beyond invitation token generation via `crypto.getRandomValues` and constant-time-safe encoding helpers.
- **Scope:** Application-level end-to-end security over the WebRTC DataChannel, plus invitation/pairing-secret handling.
  Signaling/TURN transport security is covered in [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md) and
  [SECURITY.md](../SECURITY.md).
- **Wire-level companion:** [protocols/DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md).

## 1. Security goals and non-goals

Goals:

- **Confidentiality:** signaling and TURN infrastructure cannot read file bytes or transfer metadata (names, sizes, manifest).
- **Integrity:** modified, reordered, duplicated, or truncated frames are rejected.
- **Peer authentication:** an active man-in-the-middle on the signaling/key-exchange path who has the invitation link
  can be detected by users comparing a safety code over a trusted channel; an attacker who lacks the pairing secret
  cannot derive keys even if they fully control signaling.
- **Forward secrecy (session-scoped):** ephemeral ECDH per session; no long-term application keys or accounts exist.
- **Key isolation:** private/derived keys stay in browser memory; never sent to the server or logged.
- **Replay/nonce safety:** unique nonces per key, strict counters, fatal handling of any mismatch.

Non-goals and limits:

- No protection against a compromised or malicious application origin, build pipeline, browser extension, or endpoint
  malware. The origin serves the code that performs encryption.
- No anonymity: WebRTC exposes IP addresses to peers/relays depending on the path.
- No post-compromise security/rekeying in v1 (no Ratchet). Every session gets fresh ephemeral keys; a session ends at
  counter exhaustion or disconnect.
- No deniability, traffic-analysis resistance, or padding. Frame sizes reveal chunk-size patterns.
- JavaScript cannot guarantee physical zeroization of memory; key references are dropped promptly and mutable byte
  buffers are overwritten best-effort.

## 2. Primitives

| Purpose | Primitive | Web Crypto usage |
| --- | --- | --- |
| Ephemeral key agreement | ECDH over NIST P-256 (`P-256`) | `generateKey({name:"ECDH", namedCurve:"P-256"}, false, ["deriveBits"])`; public key exported `raw` (65-byte uncompressed point, `0x04 || X || Y`). |
| Hashing / transcript | SHA-256 | `crypto.subtle.digest("SHA-256", …)` |
| Key derivation | HKDF-SHA-256 (RFC 5869) | `crypto.subtle.deriveBits({name:"HKDF", hash:"SHA-256", salt, info}, key, bits)` — extract + expand |
| Confirmation / safety-code PRF | HMAC-SHA-256 | `crypto.subtle.sign/verify` or `deriveKey` with HMAC key |
| Authenticated encryption | AES-256-GCM (96-bit nonce, 128-bit tag) | `crypto.subtle.encrypt/decrypt({name:"AES-GCM", iv: nonce, additionalData: header}, key, plaintext)` |
| Randomness | CSPRNG | `crypto.getRandomValues` / `generateKey`. Never `Math.random`. |

No custom cipher, KDF, nonce scheme, or RNG is introduced. Web Crypto requires a secure context (HTTPS or localhost);
the client refuses to start a session without it.

## 3. Roles and trust inputs

- The signaling service assigns each participant a role at join: `sender` (room creator, WebRTC offerer, DataChannel
  creator) or `receiver` (joiner, answerer, channel accepter). Roles are bound into the transcript.
- Both parties share: `transferId` (32 bytes, public to the server), `pairingSecret` (32 bytes, never sent to the
  server; transported only in the invite URL fragment), their own role, and the peer's role.
- `pairingSecretBytes` and `transferIdBytes` are the raw 32-byte decodings of the canonical base64url tokens.
- Peer public keys and nonces are untrusted until the confirmation MACs and safety-code comparison succeed.

## 4. Handshake protocol

Precondition: the DataChannel `peerdrop-transfer-v1` is open; both sides are in `RECIPIENT_CONNECTED`/`AUTHENTICATING`.

1. **Generate:** each peer generates an ephemeral P-256 ECDH key pair (private key non-extractable) and a 32-byte
   random nonce.
2. **Exchange `handshake.hello`:** each sends `{v:1, type:"handshake.hello", role, publicKey, nonce}` as a plaintext text
   frame (≤ 1,024 bytes). Validate exact schema, role equals the assigned role, canonical base64url, decoded lengths
   65/32, `publicKey[0] == 0x04`, and that importing the point as an ECDH P-256 public key succeeds (rejects off-curve
   and invalid points). Reject duplicates or wrong order-independent duplicates of the same role.
3. **Compute shared secret:** `Z = ECDH(myPrivateKey, peerPublicKey)` (32 bytes).
4. **Canonical transcript:**
   ```
   LP(x) = uint32_be(len(x)) || x
   transcript = LP("peerdrop/v1/transcript")
             || LP("P256-HKDF-SHA256-AES256GCM")
             || LP(transferIdBytes)                 # 32 bytes
             || LP("sender")   || LP(senderPublicKey)    || LP(senderNonce)
             || LP("receiver") || LP(receiverPublicKey)  || LP(receiverNonce)
   transcriptHash = SHA-256(transcript)
   ```
   Label lengths: `"peerdrop/v1/transcript"` = 22 bytes; suite = 26 bytes. Keys are always ordered sender then receiver
   regardless of message arrival order.
5. **Pairing salt:**
   `pairingSalt = SHA-256(ASCII("peerdrop/v1/pairing-salt") || pairingSecretBytes || transferIdBytes)`.
   The raw pairing secret is never hashed directly into a value sent anywhere; it only salts local HKDF extraction.
6. **Key schedule:** HKDF-SHA-256 with `salt = pairingSalt`, `IKM = Z`, and `info = ASCII(label) || transcriptHash`:

   | Label | Length | Use |
   | --- | --- | --- |
   | `peerdrop/v1/key/sender-to-receiver` | 32 | AES-256-GCM key `k_s2r`; encrypt: sender, decrypt: receiver |
   | `peerdrop/v1/key/receiver-to-sender` | 32 | AES-256-GCM key `k_r2s`; encrypt: receiver, decrypt: sender |
   | `peerdrop/v1/nonce/sender-to-receiver` | 8 | Nonce prefix `nonce_s2r` |
   | `peerdrop/v1/nonce/receiver-to-sender` | 8 | Nonce prefix `nonce_r2s` |
   | `peerdrop/v1/confirm/sender` | 32 | HMAC-SHA-256 key `k_confirm_s` |
   | `peerdrop/v1/confirm/receiver` | 32 | HMAC-SHA-256 key `k_confirm_r` |
   | `peerdrop/v1/safety-code` | 32 | Safety-code seed `k_safety` |

   Each value uses a distinct `info`. Distinct directional keys prevent nonce/key reuse across directions. The
   transcript hash binds protocol version, suite, session identifier, roles, public keys, and nonces.

7. **Key confirmation:** each peer computes
   `mac_sender = HMAC-SHA-256(k_confirm_s, transcriptHash)` or `mac_receiver = HMAC-SHA-256(k_confirm_r,
   transcriptHash)` and sends `handshake.confirm {v:1, type:"handshake.confirm", mac}`. Each side verifies the peer's
   MAC with its own derived confirmation key using `crypto.subtle.verify` (constant-time); any mismatch, malformed value,
   or timeout (15 s) aborts the handshake, closes the channel, and discards all derived material.
8. **Safety code and explicit confirmation:** both sides derive the 16-digit code (§8) and require explicit user
   confirmation. `verify.confirm` / `verify.abort` are sent as AES-GCM-encrypted control frames (seq 0 and onward).
   Client state becomes `READY` only after peer MAC verified + local confirmation + authenticated peer `verify.confirm`.
   The sender's `manifest.propose` is ordered after its `verify.confirm` on the reliable channel, so the receiver always
   processes `verify.confirm` before any manifest.

### 4.1 Why both a pairing secret and a safety code?

- **Pairing-secret binding** stops anyone who knows `transferId` but not the invitation fragment from deriving the
  session keys, including a malicious signaling operator who sees every signaling message. Such an attacker can at most
  occupy a slot and cause a failed handshake (availability).
- **Safety-code comparison** covers the case where the attacker also obtained the invitation link (for example, it was
  forwarded or leaked) and sits actively between the peers. Without comparing the code over a channel the attacker does
  not control, the users cannot detect this MITM. The UI must state this plainly; a code users ignore provides no
  protection.

## 5. AEAD usage and nonces

- **Key/nonce pair:** each direction has its own AES-256-GCM key and 8-byte nonce prefix. Nonce =
  `noncePrefix || uint32_be(seq)`, a 96-bit IV. Prefixes are derived pseudo-randomly from the fresh per-session ECDH
  secret, so reusing a prefix across sessions is negligible (and keys are fresh regardless).
- **Counter:** starts at 0 with the first encrypted frame in that direction (which is `verify.confirm`/`verify.abort`)
  and increments by 1 for every encrypted frame of any type. The counter is never reset while the key lives. When
  `seq == 0xFFFFFFFE` is sealed, the next frame would need `0xFFFFFFFF`; the session must terminate instead. There is no
  rekey in v1.
- **AAD:** the 52-byte frame header (version, type, flags, seq, payloadLen, transferId, fileIndex, chunkIndex) is passed
  as `additionalData`. Inner control JSON is parsed only after successful decryption.
- **Failure rule:** any GCM authentication failure is fatal. No fallback key, no retry, no plaintext acceptance, no
  "best effort" partial write beyond unverified staging that must be discarded. The receiver increments its expected
  counter only after authentication succeeds.
- **Replay/order:** the DataChannel is ordered and reliable; `seq == expected` is enforced, so duplicate, skipped, or
  reordered frames abort. A replayed old frame fails both counter and GCM checks.
- **Limits:** frame plaintext ≤ 65,536 bytes for chunks, ≤ 16,384 bytes for control JSON. Plaintext lengths and chunk
  counts are validated against the accepted manifest. A 32-bit counter allows 2^32−1 frames per direction; even at
  64 KiB chunks this exceeds any realistic transfer and session TTL.

## 6. Pairing secret and invitation handling

- 32 bytes from `crypto.getRandomValues`; canonical base64url (43 chars) in the URL fragment. Generated by the sender;
  never sent to the signaling server in any form.
- Stored only in JS memory for the session. The receiver strips the fragment from the address bar/history via
  `history.replaceState` before any network request; the sender builds the link client-side without navigating.
- Never persisted in cookies, `localStorage`, `sessionStorage`, IndexedDB, OPFS, Cache Storage, service workers, logs,
  analytics, error trackers, or crash dumps. Never placed in server-visible URLs/query strings/Referer headers.
- Window/tab close or reload loses the secret by design; the invitation then must be re-shared.
- The implemented codec (`apps/web/src/features/pairing/invitation.ts`) enforces canonical shape, rejects non-canonical
  trailing bits, rejects query-based invitation material, and provides best-effort buffer wiping (`wipeBytes`).

## 7. Key and buffer lifecycle

| Event | Action |
| --- | --- |
| Session start | Generate a fresh ephemeral key pair and fresh nonces for every session/DataChannel; no reuse across sessions, channels, tabs, or reconnections (v1 requires a new session after ICE restart or channel loss). |
| Handshake success | Import derived AES/HMAC keys as non-extractable `CryptoKey`s where Web Crypto permits; zero counters; if both directions derive, never export raw keys to JS. |
| Handshake failure/abort | Close channel, drop keys/transcripts, zero mutable buffers, state `FAILED`. |
| Transfer completion | Send/receive final authenticated completion, then perform full cleanup; drop keys on session teardown. |
| Cancel/error/disconnect | Same cleanup immediately, idempotently. |
| Counter exhaustion | Terminate session before reuse; new session required. |
| Tab close | Browser reclaims memory; nothing persisted. |

Web Crypto `deriveKey`/`importKey(..., extractable=false)` prevents reading key bytes back into JavaScript. Where raw
bytes must pass through JS (ECDH `deriveBits`, HKDF outputs, HMAC outputs), buffers are overwritten with zeros after use
on a best-effort basis; this does not guarantee physical erasure (GC copies, engine internals).

## 8. Safety code derivation

Input: 32-byte `k_safety` (derived per §4.6). Output: 16 decimal digits in four groups of four (`XXXX XXXX XXXX XXXX`).

```
block_i(counter) = HMAC-SHA-256(k_safety, ASCII("peerdrop/v1/safety-code/block") || uint32_be(counter))
x                = uint32_be(block_i[0..4])
if x >= 4_294_960_000: discard this block and continue with counter + 1   # rejection sampling
else: emit (x mod 10_000) as four zero-padded decimal digits; continue with counter + 1
stop after 4 emitted groups
```

- `4,294,960,000 = floor(2^32 / 10,000) × 10,000 = 429,496 × 10,000`, so accepted values are uniform over
  `0..9,999` per group (rejection probability ≈ 2.235 × 10⁻⁷ per block).
- Output entropy: `4 × log2(10,000) ≈ 53.15 bits`. Both sides compute identical codes from the shared key and
  transcript; a mismatching code indicates a different key/transcript (e.g., active MITM), and users must abort.
- **Worked algorithm vector (not a security recommendation):** for `k_safety = 32 zero bytes`, the four accepted groups
  are `4347 0540 8899 7530` (counters 0–3, no rejections).
- The code is not a substitute for the pairing-secret binding and is never transmitted. Display must use a font with
  unambiguous digits and grouping; accessibility text must read the full code.
- The derivation function must be written as a pure function over a block producer so tests can deterministically
  exercise the rejection branch (no realistic seed search required).

## 9. Whole-file integrity scope

- AES-GCM authenticates each frame and its header. A receiver additionally enforces exact byte counts and chunk order.
- For files ≤ 64 MiB, the receiver reassembles the verified plaintext and compares its SHA-256 with the manifest digest;
  `digestVerified: true` is reported only then. `SHA-256("")` base64url =
  `47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU` (empty-file vector).
- For files > 64 MiB, no digest is carried in v1; completion means every chunk authenticated and the byte count matched.
  UI and docs must not describe this as whole-file digest verification. A future version may introduce a reviewed
  incremental SHA-256 implementation and lower/raise the threshold with test vectors.

## 10. Threat analysis of this design

| Threat | Result with v1 design |
| --- | --- |
| Passive signaling/TURN observer | Sees signaling metadata and ciphertext only (TLS to edge + DTLS + application AES-GCM). Cannot read manifests or files. |
| Malicious signaling operator without pairing secret | Can deny service, drop/reorder signaling (breaking the connection), or occupy a slot; cannot derive `pairingSalt`/keys or forge confirmation MACs; cannot decrypt data. |
| Active MITM who knows the invite link | Can relay/replace ECDH hellos (two separate key sets). Confirmation MACs pass on each side because each side derives with the MITM. Only safety-code comparison detects it — hence explicit user confirmation is mandatory before READY. |
| Attacker who joins with `transferId` only | Cannot complete the handshake (no pairing secret → different keys/salt); session fails visibly. Slot squatting is a DoS; expiry limits it. |
| Replay/duplicate/reordered frames | Rejected by seq/counter checks and GCM AAD/nonce; fatal abort. |
| Modified header/ciphertext/tag | GCM authentication fails; fatal abort. |
| Reflected frames | Directional keys mean a peer's own frame cannot be decrypted as incoming; rejected. |
| Nonce/counter reuse | One key per direction per session; counter never reset; termination before overflow. |
| Downgrade | No negotiation in v1; suite string bound in transcript; any unknown version/suite aborts. |
| Compromised origin/dependency/browser | Outside the boundary: code can exfiltrate secrets or weaken crypto. Mitigated only by supply-chain hygiene and review, not by the protocol. |
| Compromised endpoint/malware | Outside the boundary. |
| Quantum adversary (harvest-now-decrypt-later) | ECDH P-256 is not post-quantum. Not mitigated in v1; disclose if relevant to users. |

## 11. Verification obligations (before claiming implementation)

1. **Static/interop vectors:** P-256 ECDH shared-secret known-answer tests (RFC 5114/5903-style or independently
   generated), SHA-256 empty vector, HKDF-SHA-256 vectors from RFC 5869 applied to the exact labels above, HMAC-SHA-256
   confirmation vectors, safety-code vectors including rejection sampling via injected block producer.
2. **Cross-browser:** identical keys, transcript hashes, confirmation MACs, safety codes, and ciphertexts for fixed
   inputs in Chromium and (when supported) Firefox/WebKit.
3. **Negative tests:** wrong role, swapped keys/nonces, modified transcript fields, truncated/oversized hellos, wrong
   MACs, modified AAD/ciphertext/tag, wrong `transferId`, duplicate/out-of-order `seq`, counter boundary.
4. **Implementation review:** confirm non-extractable keys, no key logging, cleanup on every terminal path, and no
   plaintext DataChannel traffic after handshake confirmation.
5. **External review:** independent cryptographic/protocol review is recommended before any public production claim.
   Until then, documentation must describe the scheme as reviewed-in-design, not audited.

## 12. Review status

- **Designed:** 2026-12-31. No external cryptographic review performed. Re-review required before Day 3 merge and before
  any production release, and whenever labels, transcript fields, primitives, nonce construction, limits, or the safety
  code change.
