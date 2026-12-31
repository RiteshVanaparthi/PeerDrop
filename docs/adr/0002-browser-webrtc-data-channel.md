# ADR 0002 — Browser WebRTC DataChannel as the data plane

- **Status:** Accepted. Design only; no WebRTC client code exists in Day 1.
- **Date:** 2026-12-31

## Context

File bytes must move directly between two browsers without transiting the application server, with integrity,
ordering, congestion control, NAT traversal, and a fallback relay when direct connectivity fails. The client must
stay browser-only and cannot install native software.

## Decision

Use a single **ordered, reliable `RTCDataChannel`** (label `peerdrop-transfer-v1`, created by the sender) on an
`RTCPeerConnection` as the only data plane.

- The signaling service relays only validated SDP offers/answers and ICE candidates, and mints short-lived TURN
  credentials. STUN plus self-hosted coturn (ADR 0004) provide connectivity.
- WebRTC's DTLS-SRTP protects transport hops; PeerDrop adds **application-level E2EE** (ADR 0005) before any file
  or manifest bytes enter the channel. E2EE is required because the signaling operator is not trusted with content
  and because TURN relays must see ciphertext only.
- File payloads use a versioned binary frame with 64 KiB plaintext chunks, per-direction AEAD keys, strict
  sequence/counter checks, and explicit backpressure (`bufferedAmount` checked against a high-water mark; single
  sender loop). Manifest and control messages use the same authenticated frame with a control frame type.
- Completion is driven by receiver acknowledgements after authentication, byte-count checks, digest checks (for
  files ≤ 64 MiB), and writer finalization — not by the sender's local send loop finishing.
- A closed channel is terminal for the attempt. Reconnection or ICE restart requires a fresh session and handshake;
  v1 does not attempt to resume a transfer.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Relay all bytes through the Go server | Contradicts the privacy promise, requires server storage/bandwidth, raises cost and liability. |
| WebSocket/HTTP streaming between browsers via server | Same problem as above; server sees plaintext unless redundant E2EE is added, and server bandwidth is the bottleneck. |
| WebTorrent / BitTorrent trackers | Heavier, harder NAT traversal, unpredictable browser support, reputation and abuse issues; overkill for one-to-one transfer. |
| libp2p / custom WebRTC stack | Much larger dependency and maintenance surface in the browser; WebRTC is native. |
| Multiple unordered channels / SCTP tuning | Adds complexity without benefit for a reliable ordered stream; one channel simplifies sequencing and consent. |
| Reliance on DTLS alone | TURN and signaling infrastructure terminate or observe transport; operator-blind content requires application E2EE. |

## Consequences

- **Positive:** no server-side file storage or content transit; native congestion control and NAT traversal;
  authenticated encryption end to end; well-defined browser APIs.
- **Negative:** connectivity can fail on restrictive networks, especially because TURN TLS/TCP relay is disabled in
  v1; users behind UDP-blocking firewalls may be unable to transfer. Both browsers must stay open for the entire
  transfer. WebRTC reveals IP addresses to peers/relays.
- **Performance:** data-channel throughput depends on browser, CPU (AES-GCM), and path; the design avoids
  whole-file memory buffering where File System Access or OPFS is available, otherwise memory-bounded fallback
  applies. Each frame consumes one nonce counter; a session must end before counter `0xFFFFFFFF`.
- **Test obligations:** two isolated browser contexts with byte-for-byte output verification, slow-consumer
  backpressure, cancellation, disconnect, tamper detection, and TURN-only path tests (Days 3–4; see
  [DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md) §9).

## References

- [ADR 0005 — Pairing and E2EE](0005-pairing-e2ee-protocol.md)
- [DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md)
- [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md)
