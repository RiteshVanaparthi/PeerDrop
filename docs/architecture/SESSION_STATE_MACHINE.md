# Session and Transfer State Machines

- **Status:** The client session transition table is implemented and tested in
  [`apps/web/src/domain/sessionMachine.ts`](../../apps/web/src/domain/sessionMachine.ts) (pure module; not yet wired
  to live sessions). The server room projection and transfer state machine are design targets for Days 2–4.
- **Related:** [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md) · [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) ·
  [SIGNALING_V1.md](../protocols/SIGNALING_V1.md) · [DATA_CHANNEL_V1.md](../protocols/DATA_CHANNEL_V1.md)

## 1. Why three state machines

No single participant can observe the whole system:

- The **client session machine** tracks what one browser knows about the end-to-end session (signaling, peer
  connection, authentication, consent, transfer, terminal outcome).
- The **server room projection** tracks only what the signaling service can observe (occupancy, a pending
  SDP offer/answer, closures). It must never claim `READY` or `TRANSFERRING`, because it cannot see the
  DataChannel or the E2EE handshake.
- The **transfer state machine** (client-side, planned) tracks manifest consent and chunk progress inside an
  already-authenticated session.

## 2. Client session states (implemented)

| State | Meaning | Typical entry |
| --- | --- | --- |
| `CREATED` | Local session object initialized; no network or room binding yet. | Sender starts a session, or receiver begins from a parsed invitation. |
| `WAITING_FOR_RECIPIENT` | Local session exists and is waiting for confirmed peer presence; the sender has published the invitation, or the receiver has started joining. Server room state is typically `WAITING_FOR_PEER`. | Invitation published (sender) or invitation accepted locally for joining (receiver). |
| `RECIPIENT_CONNECTED` | A peer is present on the signaling path and/or the WebRTC peer connection is being established; **not yet authenticated**. | Peer joined; SDP/ICE underway. |
| `AUTHENTICATING` | WebRTC DataChannel is open; ECDH handshake, confirmation MACs, safety-code display, and explicit user confirmation are in progress. | Channel open and hello exchanged. |
| `READY` | Handshake verified, peer `verify.confirm` authenticated, and local user confirmed the safety code. No file data has been sent yet. | Both sides confirmed. |
| `TRANSFERRING` | Receiver accepted the manifest; encrypted chunks are flowing under backpressure. | Sender receives `manifest.accept`. |
| `PAUSED` | User-requested local pause of a running transfer (not a network failure). | User pauses while in `TRANSFERRING`. |
| `RECONNECTING` | A recoverable interruption is being probed (signaling WebSocket drop, brief channel interruption before a terminal decision). | Transport/connection signal. |
| `COMPLETED` | Receiver finalized every file and the sender verified a matching receiver `transfer.complete`. Terminal. | `transfer.complete` verified. |
| `CANCELLED` | Either side ended the session or the receiver rejected the manifest. Terminal. | User cancel, `manifest.reject`, peer leave. |
| `EXPIRED` | Server-authoritative TTL/idle expiry or invitation expiry. Terminal. | `session.closed { reason: "expired" }` or local TTL timer. |
| `FAILED` | Protocol, cryptographic, write, timeout, or closed-channel failure. Terminal. | Any fatal error path. |

### 2.1 Transition matrix (normative, mirrored by code and tests)

| From \ To | WAITING_FOR_RECIPIENT | RECIPIENT_CONNECTED | AUTHENTICATING | READY | TRANSFERRING | PAUSED | RECONNECTING | COMPLETED | CANCELLED | EXPIRED | FAILED |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| `CREATED` | ✓ | | | | | | | | ✓ | | ✓ |
| `WAITING_FOR_RECIPIENT` | | ✓ | | | | | ✓ | | ✓ | ✓ | ✓ |
| `RECIPIENT_CONNECTED` | | | ✓ | | | | ✓ | | ✓ | ✓ | ✓ |
| `AUTHENTICATING` | | | | ✓ | | | ✓ | | ✓ | ✓ | ✓ |
| `READY` | | | | | ✓ | | ✓ | | ✓ | ✓ | ✓ |
| `TRANSFERRING` | | | | | | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `PAUSED` | | | | | ✓ | | ✓ | | ✓ | ✓ | ✓ |
| `RECONNECTING` | ✓ | ✓ | | ✓ | ✓ | ✓ | | | ✓ | ✓ | ✓ |
| `COMPLETED` | | | | | | | | | | | |
| `CANCELLED` | | | | | | | | | | | |
| `EXPIRED` | | | | | | | | | | | |
| `FAILED` | | | | | | | | | | | |

No self-transitions are allowed, and terminal states (`COMPLETED`, `CANCELLED`, `EXPIRED`, `FAILED`) have no exits.
The module exposes `SESSION_STATES`, `SESSION_TRANSITIONS`, `TERMINAL_STATES`, `isTerminalState`,
`canTransition`, `transitionSession`, and `assertTransition`; `transitionSession` returns a discriminated result
(`INVALID_TRANSITION` vs `TERMINAL_STATE`) instead of silently ignoring illegal transitions.

### 2.2 Invariants the future runtime must add on top of the table

The pure table only answers "is this edge legal?" It does not prove the underlying event occurred. Runtime code
must gate every transition on authenticated evidence:

- For a sender, `CREATED → WAITING_FOR_RECIPIENT` only after the server-issued `session.created` confirms
  `transferId`/expiry and the pairing secret exists in memory. For a receiver, the same edge occurs after the
  invitation fragment is validated (and stripped from history) and local joining begins; peer presence is confirmed
  only on the next edge.
- `* → AUTHENTICATING` only after the DataChannel labeled `peerdrop-transfer-v1` is open.
- `AUTHENTICATING → READY` only when all three conditions hold: peer `handshake.confirm` verified, local user
  explicitly confirmed the safety code, and the peer's encrypted `verify.confirm` was authenticated.
- `READY → TRANSFERRING` only for the sender after a verified `manifest.accept` (receiver enters `TRANSFERRING`
  after local acceptance is sent), never merely because the manifest was sent.
- `TRANSFERRING → COMPLETED` only for the sender after verifying `transfer.complete` against the manifest; the
  receiver enters `COMPLETED` after finalizing all files and sending `transfer.complete` (or a local
  `FINALIZING`/`COMPLETED` transfer sub-state).
- `RECONNECTING` is entered only from non-terminal states and must record the state it came from. Recovery edges
  back to `WAITING_FOR_RECIPIENT`, `RECIPIENT_CONNECTED`, `READY`, `TRANSFERRING`, or `PAUSED` are permitted
  **only if the underlying resource is still valid**:
  - a signaling WebSocket reconnect within the in-memory resume grace leaves the DataChannel and keys intact;
    the session returns to its recorded pre-reconnect state;
  - if the DataChannel itself closed, keys are discarded and the session must go to `FAILED` (or `CANCELLED` if
    the user ended it), never back to `TRANSFERRING`/`PAUSED`. An ICE restart requires a fresh session and fresh
    handshake.
- Any `AUTHENTICATING` failure, AEAD authentication failure, sequence mismatch, illegal message, or missed
  handshake/connection timeout goes to `FAILED`, except explicit user abort or rejection, which goes to `CANCELLED`.
- The server-side room cannot see `AUTHENTICATING`, `READY`, `TRANSFERRING`, `PAUSED`, or client terminal states
  beyond closing the room on leave/timeout. Disconnect notifications map to peer presence, not to claims that the
  data plane stopped.

### 2.3 Guard conditions and side effects (planned)

| Trigger | Required guard | Side effects |
| --- | --- | --- |
| Session created | Valid config; server room created; expiry received | Generate pairing secret in memory; build invitation fragment; start local expiry timer |
| Peer joined / signaling connected | `peer.joined` / channel connecting | Update presence UI; start WebRTC negotiation |
| Channel open | Correct label `peerdrop-transfer-v1`; architecture role known | Generate ephemeral key pair + nonce; send `handshake.hello`; start 15 s handshake timer |
| Handshake verified | Valid peer hello, MAC verified, canonical transcript | Derive keys; display safety code; await explicit user confirmation |
| User confirms + peer confirmed | No abort, no timeout, no error | Send encrypted `verify.confirm`; enter `READY`; discard handshake timer |
| Manifest accepted | Valid manifest, user acceptance, authenticated `manifest.accept` | Begin single-loop bounded chunk sending / receiving |
| Cancel / reject / leave | Any non-terminal state | Stop loops, close channel/peer connection, clear timers, drop keys, abort writers, revoke URLs, best-effort wipe |
| Disconnect / timeout / error | Non-terminal state | Enter `RECONNECTING` only for recoverable signaling; otherwise terminal `FAILED`/`EXPIRED` and full cleanup |

## 3. Transfer state machine (planned)

Nested inside a client session; transitions only in the direction shown plus failure/cancel exits from any
non-terminal state.

```
IDLE ──manifest.propose──▶ OFFERED ──manifest.accept──▶ ACCEPTED ──▶ PREPARING ──▶ TRANSFERRING
  ▲                          │                                                         │
  │                          └──manifest.reject──▶ REJECTED (terminal)                  │
  │                                                                                    ▼
  └────────────────────────────────────────────────────────────────────────────── VERIFYING
                                                                                       │
                                                                                       ▼
                                                                                   FINALIZING
                                                                                       │
                                                                                       ▼
                                                                                   COMPLETED
```

- `OFFERED`: sender sent a validated manifest; no file chunk may be sent.
- `ACCEPTED`: receiver's authenticated `manifest.accept` received; sender schedules chunks. Receiver has created
  its destination writers (direct-to-disk or staging) before sending acceptance or fails cleanly.
- `PREPARING`: open writers, initialize per-file digest state for files ≤ 64 MiB, reset chunk counters.
- `TRANSFERRING`: chunks flow in file order. Receiver sends `file.complete` after each file is authenticated,
  length-checked, digest-checked (when applicable), and finalized. `PAUSED`/resume is local scheduling only and
  never relaxes protocol checks.
- `VERIFYING`: after the final expected chunk, receiver verifies byte counts/digests and finalizes writers.
- `FINALIZING`: flush/close files atomically where the browser permits, then send `transfer.complete`.
- `COMPLETED` (sender view): only after matching `transfer.complete`. Receiver view: after local finalization and
  sending completion.
- Terminal failure branches: `REJECTED`, `CANCELLED`, `FAILED`; expiry and disconnect are session-level terminals
  that abort any transfer state. A rejected manifest sends zero chunks.

## 4. Server room projection (planned, Day 2)

```
WAITING_FOR_PEER ──join──▶ PAIRED ──valid signal.offer──▶ NEGOTIATING ──valid signal.answer──▶ SIGNALING_COMPLETE
       │                     │                                │                                  │
       └─────────────────────┴──── leave / TTL / fatal error / resume grace expiry ─────────────┴──▶ CLOSING ──▶ CLOSED
       └── TTL / idle timeout ─────────────────────────────────────────────────────────────────────────────▶ EXPIRED
```

- The server states are strict observables. `SIGNALING_COMPLETE` means SDP answer was relayed, nothing more.
- A member WebSocket disconnect marks that slot absent, notifies the peer (`peer.presence { present: false }`), and
  starts a 30 s reconnect grace (capped by room TTL). `session.resume` within grace restores the slot; otherwise
  the room closes and the remaining member receives `session.closed { reason: "peer_timeout" }`.
- Graceful server shutdown closes all rooms with `session.closed { reason: "server_shutdown" }` then WebSocket
  close `1001`; no state survives the restart.
- State lives in memory only ([ADR 0003](../adr/0003-in-memory-ephemeral-sessions.md)). There is no cross-restart
  resume and no transfer resume.

## 5. Recovery vocabulary (must not be conflated)

| Term | Scope | Survives | Status |
| --- | --- | --- | --- |
| Signaling resume | WebSocket reconnect to the same in-memory room with `resumeToken` within 30 s | Brief signaling drop only; not tab reload, not server restart | Planned Day 2 |
| ICE restart / peer reconnection | New WebRTC connection after path failure | Requires new session + new E2EE handshake; existing transfer aborted | Out of v1 |
| Transfer resume | Continue partial file after disconnect | Nothing in v1; restart from byte 0 in a new session | Not supported |
| Durable session/bookmark | Reopen after reload/restart | Not offered | Not supported |

## 6. Test obligations

Implemented now:

- The full transition table equals the documented matrix; all permitted pairs accepted; every undocumented pair
  rejected with the correct reason; terminal states immutable; happy path enforced; recovery requires
  `RECONNECTING`; skipping authentication is rejected.

Before wiring the runtime (Days 2–4):

- Unit-test the runtime reducer with injected clock/timers and event fakes; assert cleanup runs once on every
  terminal path; assert no transition depends solely on UI intent (must consume authenticated protocol events);
  test `RECONNECTING` guards (intact channel vs closed channel); test terminal states produce no side effects.
