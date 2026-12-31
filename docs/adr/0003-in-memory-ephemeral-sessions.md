# ADR 0003 — In-memory ephemeral sessions with no persistence

- **Status:** Accepted. Design only; no room/session runtime exists in Day 1.
- **Date:** 2026-12-31

## Context

PeerDrop coordinates short-lived one-to-one transfers. Persistent session storage would create a database to
operate, back up, secure, and eventually delete, while also retaining metadata that the product promises to minimize.
The zero-cost target favors the smallest possible operational surface.

## Decision

Keep **all signaling room state in process memory** and persist nothing about sessions.

- A room exists only while the signaling process holds it: `transferId`, participant slots, pending SDP offer,
  per-role hashed resume tokens, signalling projection state, expiry, and timers. Room TTL defaults to 900 s,
  idle timeout 300 s, and reconnect grace 30 s (target defaults, validated configuration in Day 2).
- Resume tokens are stored only as SHA-256 hashes. Raw tokens and pairing secrets are never logged or persisted.
- A process restart, crash, or deploy destroys every room. Clients receive failure/closure, and the user starts a
  new session with a new invitation. There is no cross-restart resumability and no durable transfer checkpoints.
- The "resume" feature is strictly **transient reconnection** to a still-live room within the reconnect grace
  window; it is not file-transfer resumability. A lost DataChannel or browser tab ends the transfer attempt.
- Multi-instance deployment is therefore not supported: there is no shared room store or cross-instance routing.
  One signaling container per deployment; Caddy proxies to it by service name.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| PostgreSQL/Redis room store | Adds a stateful dependency, credentials, backups, migrations, and persistent metadata; unnecessary for 15-minute rooms. |
| Signed stateless room tokens (JWT-style) | Cannot enforce single occupancy, revocation, presence, or server-side rate limits without shared state; replay complexity. |
| Sticky multi-instance routing | Requires load balancer state and shared TTL/resume bookkeeping; overkill for a single free-tier VM. |
| Durable transfer checkpoints | Requires authenticated, encrypted-at-rest checkpoint storage on clients/servers and re-keying design; out of scope for v1. |

## Consequences

- **Positive:** no database to secure or back up; no at-rest user metadata; restart is fail-closed and clean;
  accounting for privacy is simpler; container root filesystem can remain read-only.
- **Negative:** every restart drops active setup sessions; no horizontal scaling or HA; capacity is bounded by
  one process (target limits: 500 rooms, 1,000 concurrent connections). Free-tier VM maintenance can interrupt
  sessions.
- **Implementation constraints:** all room mutation must be serialized (single mutex or actor loop) without
  network I/O under the lock; expiry sweepers and reconnect timers must be injectable-clock testable; graceful
  shutdown must close rooms and notify WebSockets within the shutdown budget.
- **Documentation obligations:** UI and docs must say "setup session expired; start again" rather than implying
  a transfer can resume after a server restart or browser reload.

## References

- [SIGNALING_V1.md](../protocols/SIGNALING_V1.md) §6
- [SESSION_STATE_MACHINE.md](../architecture/SESSION_STATE_MACHINE.md)
- [OPERATIONS.md](../OPERATIONS.md)
