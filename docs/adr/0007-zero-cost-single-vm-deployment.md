# ADR 0007 — Zero-cost single-VM deployment target

- **Status:** Accepted. Compose topology, images, Caddyfile, scripts and CI workflow are implemented and validated
  locally; **no public deployment exists**. Zero-cost eligibility is not guaranteed.
- **Date:** 2026-12-31

## Context

PeerDrop is a side project with a hard budget target of $0 recurring cost where free resources exist. It still
needs HTTPS/WSS with valid certificates, a public IP for WebRTC TURN relay, reproducible deployment, and a
reasonable security posture. Free tiers have limited CPU, RAM, storage, and egress, and may reclaim idle instances.

## Decision

Target a **single small Linux VM running Docker Compose**, with everything self-hosted:

- **Caddy** (built from pinned Caddy 2.11.9 source with Go 1.27.5 and patched modules) terminates TLS with automatic
  ACME, serves the static React build from `/srv`, applies CSP/security headers, proxies `/healthz`, `/readyz`,
  `/api/*`, `/ws` to `signaling:8080`, and serves SPA fallback while returning real 404s for missing `/assets/*`.
- **Signaling**: distroless non-root Go container built from `services/signaling/Dockerfile`, on a private Compose
  bridge, never published directly; read-only, `cap_drop: ALL`, no shell, healthcheck via `-healthcheck`.
- **coturn**: host-networked relay per [ADR 0004](0004-self-hosted-coturn.md), sharing the same VM.
- **Persistence:** only Caddy's `caddy_data` and `caddy_config` volumes plus the file-based TURN secret; no
  application database. Logs use bounded `json-file` rotation.
- **Operational model:** one instance, restart policies, Docker healthchecks, fail-closed production config, and
  documented manual verification. No managed cloud dependency, paid TURN, CDN, or observability SaaS.
- **DNS/TLS:** operator supplies a domain (e.g., free dynamic DNS subdomain) pointing at the VM's public IPv4;
  Caddy obtains certificates automatically. No ACME email is wired in Day 1.
- **Zero-cost honesty:** free-tier availability, egress quotas, bandwidth, CPU limits, idle reclamation, and DNS
  provider continuity are outside the repository's control. TURN relay traffic is bounded (`total-quota=64`,
  `max-bps=5000000`, 41 relay ports by default) but can still consume the monthly egress allowance. There is no
  uptime SLA; documents and UI say so.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Free PaaS (Render/Fly/Railway free tiers) | Usually no free TURN/UDP relay, sleeping/reclaiming services break sessions, and WebSocket/egress limits are tight. |
| Static hosting + external signaling | Cross-origin complexity plus a second provider; still needs a host for signaling and TURN. |
| Serverless signaling | Persistent WebSocket rooms and in-memory state do not fit request-scoped functions cleanly; vendor lock-in. |
| Paid VPS with guaranteed SLA | Violates the $0 target; operators who need reliability can substitute a paid VM using the same Compose model. |
| Kubernetes | Unnecessary operational overhead and cost for a single VM. |

## Consequences

- **Positive:** reproducible, portable Compose stack; easy local reproduction of every service; no vendor lock-in;
  tiny resource footprint (128 MiB/0.5 CPU limits per service); ACME automation; no data at rest to back up beyond
  TLS material and config.
- **Negative:** single point of failure; no HA, autoscaling, or zero-downtime deploy (rolling restart drops active
  in-memory sessions); IPv6-only hosts or port 80/443 conflicts are unsupported; Docker Desktop cannot faithfully
  exercise `network_mode: host` coturn or port 80; free-tier terms can change without notice.
- **Deployment verification:** must be done on a real Linux VM with a real domain and UDP/TURN path before claiming
  deployed; current validation is configuration, image, and local integration checks only (see
  [PROJECT_STATE.md](../../PROJECT_STATE.md)).

## References

- [DEPLOYMENT.md](../DEPLOYMENT.md)
- [OPERATIONS.md](../OPERATIONS.md)
- [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md) §6
