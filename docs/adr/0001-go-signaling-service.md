# ADR 0001 — Go signaling service with a minimal HTTP surface

- **Status:** Accepted. Day 1 HTTP/config/logging foundation implemented; signaling runtime is a Day 2 target.
- **Date:** 2026-12-31

## Context

PeerDrop needs a small control-plane service that validates room admission, relays SDP/ICE between two browsers,
mints short-lived TURN credentials, and enforces expiry and abuse controls. It must be easy to deploy on a tiny
free-tier VM, cheap to operate, auditable, and incapable of receiving file payloads. The client is browser-only;
the signaling service is the only custom server-side component.

## Decision

Implement the signaling service in **Go 1.27.5** with the standard library as the dependency baseline:

- HTTP surface today: `GET`/`HEAD` `/healthz`, `/readyz`, and `/ws`; JSON errors for `404`/`405`; fail-closed
  environment configuration; structured allowlisted logging; graceful shutdown with a `draining` readiness state.
- `/ws` currently enforces an exact origin allowlist and returns `501 NOT_IMPLEMENTED`; it never upgrades.
- Day 2 will add a pinned, reviewed WebSocket library (`github.com/coder/websocket` is the planned candidate;
  ISC-licensed) and keep room/protocol logic behind explicit packages rather than expanding `main`.
- Production runs the compiled static binary from a distroless non-root image (`CGO_ENABLED=0`, UID/GID 65532,
  read-only root filesystem, all capabilities dropped).
- Configuration comes exclusively from environment variables, validated at startup; invalid production
  configuration exits with code `2` without echoing values.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Node.js signaling | Duplicates runtime/toolchain with the frontend and has a much larger dependency tree for a small relay service; noisier container images. |
| Rust signaling | Strong safety properties but slower iteration and fewer maintainers familiar with it for a side project; no need for that complexity at this scale. |
| Python/FastAPI signaling | Fine for prototypes, but WebSocket concurrency, deployment footprint, and supply-chain surface are less attractive than a static Go binary. |
| Serverless / managed signaling (Firebase, Pusher, Ably) | Adds a paid dependency, sends signaling metadata through a third party, and contradicts the zero-cost/self-hosted goal. |
| Raw TCP or custom UDP protocol | Reinvents reliability, framing, proxies, and TLS traversal; WebSocket over HTTPS is universally reachable through Caddy. |

## Consequences

- **Positive:** single static binary, tiny attack surface, fast startup, low memory use, straightforward
  cross-compilation, strong standard-library HTTP and crypto/rand support, and an easy hardened container.
- **Negative:** WebSocket handling will require one reviewed third-party package once sessions are implemented;
  the team must track `go.mod`/`go.sum` and govulncheck from Day 2. Go's `html/template` etc. are irrelevant here,
  and JSON validation must still be written strictly (Go's `encoding/json` is permissive by default).
- **Operational:** binding failures exit `1`; configuration errors exit `2`; `-healthcheck=URL` supports
  distroless health probes without a shell or curl.
- **Security invariants:** handlers must never accept file bytes, log payloads, or trust client-supplied roles;
  `/ws` must not be published except through Caddy.

## References

- [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md)
- [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md)
- [SECURITY.md](../SECURITY.md)
