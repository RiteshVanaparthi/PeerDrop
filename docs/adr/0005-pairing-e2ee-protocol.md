# ADR 0005 — Fragment pairing secret plus application E2EE and safety code

- **Status:** Accepted. Complete design in [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) and
  [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md); **not implemented** in Day 1 and not independently audited.
- **Date:** 2026-12-31

## Context

The signaling service is needed to introduce peers, but it must not be trusted with file content or metadata, and
it receives a `transferId` that could leak through logs or an observant operator. The receiver must explicitly
consent before data flows, and users need a way to detect an active man-in-the-middle who obtained the invitation
link. Browsers provide audited Web Crypto primitives, but no built-in transfer protocol.

## Decision

Combine a URL-fragment **pairing secret** with an application-level **E2EE handshake**, **safety-code confirmation**
and authenticated framing over the DataChannel.

1. **Invitation:** `https://<origin>/#/join/<transferId>.<pairingSecret>`. `transferId` (server-issued) and
   `pairingSecret` (browser-generated) are independent 32-byte CSPRNG values encoded as canonical 43-character
   unpadded base64url. The fragment never reaches the server; the receiver parses it, stores it in memory, and strips
   it with `history.replaceState` before any network activity. Query parameters are rejected as invitation material.
2. **Handshake:** both peers generate ephemeral non-extractable ECDH P-256 key pairs and 32-byte nonces, exchanged
   as `handshake.hello` text messages. A canonical length-prefixed transcript binds version, suite
   `P256-HKDF-SHA256-AES256GCM`, `transferId`, roles, both public keys and both nonces; `transcriptHash = SHA-256(transcript)`.
3. **Key schedule:** `pairingSalt = SHA-256("peerdrop/v1/pairing-salt" || pairingSecret || transferId)`.
   HKDF-SHA-256 (`salt = pairingSalt`, `IKM = ECDH shared secret Z`, `info = label || transcriptHash`) derives
   distinct directional AES-256-GCM keys, 8-byte nonce prefixes, directional HMAC-SHA-256 confirmation keys, and
   the safety-code seed. Roles and directions are separated.
4. **Confirmation:** each peer sends `HMAC-SHA-256(k_confirm_role, transcriptHash)`; verification is constant-time
   via `crypto.subtle.verify`. Mismatch, malformed input, or 15 s timeout aborts and discards keys.
5. **Safety code:** both sides derive 16 decimal digits in four groups from rejection-sampled HMAC-SHA-256 blocks
   (`≈53.15` bits). Users must explicitly confirm the code over a trusted channel; an encrypted `verify.confirm`
   from the peer plus the local confirmation moves the session to `READY`. This is the detection mechanism against
   a link-holding MITM; the pairing secret alone defeats anyone who has only `transferId`.
6. **Framing:** one binary format with a 52-byte header (version, frame type, flags, `seq`, `payloadLen`, 32-byte
   `transferId`, `fileIndex`, `chunkIndex`) authenticated as AAD. Nonce = `noncePrefix || uint32_be(seq)`.
   Per-direction counters start at 0, never reset, must match exactly on receipt, and terminate before `0xFFFFFFFF`.
   Any AEAD/sequence/format failure is fatal. Chunk plaintext ≤ 64 KiB; control JSON ≤ 16 KiB.
7. **Consent and integrity:** sender proposes an encrypted manifest only after `READY`; receiver must return
   encrypted `manifest.accept` before the sender transmits chunks. Completion requires receiver authentication,
   exact byte counts, writer finalization, and whole-file SHA-256 for files ≤ 64 MiB (digest omitted above threshold;
   no whole-file digest claim for larger files). Only a matching receiver `transfer.complete` yields `COMPLETED`.
8. **No downgrade/rekey:** unknown version/suite aborts. After a closed channel, ICE restart, or reconnect, v1 requires
   a new session and fresh handshake; keys are never reused across DataChannels.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Rely on DTLS only | Signaling/TURN infrastructure and network middleboxes can observe or terminate transport; operator-blind content requires application E2EE. |
| Pairing secret sent to server for room admission | Gives the server and its logs the capability; contradicts "pairing secret never sent to server". |
| Password/PAKE-only pairing | PAKE is hard to implement correctly in Web Crypto and offers weaker protection against invite-link leakage unless paired with a code; v1 keeps a high-entropy link capability plus explicit code verification. |
| Noise/HPKE/custom protocol | Not natively available in Web Crypto; custom framing of standard primitives is easier to review and test. |
| Comparing full certificate/key fingerprints | Poor usability; 16-digit grouped code has ~53 bits and is practical to compare out of band. |
| Server-side key escrow or generated keys | Server compromise would expose content; unnecessary. |

## Consequences

- **Positive:** signaling/TURN/operator cannot decrypt files or read manifests without the pairing secret; a
  signaling-only attacker without the invite link cannot complete the handshake; tampering and replay fail closed;
  consent is protocol-enforced.
- **Negative / limits:** an attacker with the invite link who actively MITMs can succeed if users skip code
  comparison, so the UX must make comparison explicit. No post-quantum protection, rekeying, deniability, or
  anonymity. Whole-file digest verification is limited to ≤ 64 MiB due to Web Crypto's non-streaming SHA-256.
  No transfer resumability.
- **Trust caveat:** the origin serves the JavaScript; a compromised origin/build/dependency defeats client-side
  crypto. This is disclosed in the UI and [PRIVACY.md](../PRIVACY.md).
- **Implementation gates:** known-answer vectors, negative handshake/frame tests, cross-browser checks, two-context
  E2E byte comparisons, and independent crypto review before claiming production security. The full cryptography
  section in [SECURITY.md](../SECURITY.md) must move from "designed" to "implemented" only when those exist.

## References

- [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md)
- [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) §2, §4
- [DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md)
