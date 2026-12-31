# ADR 0004 — Self-hosted coturn for TURN relay

- **Status:** Accepted. Hardened coturn image, entrypoint and Compose definition implemented; credential minting
  and live relay verification are Day 2+ targets.
- **Date:** 2026-12-31

## Context

WebRTC peer-to-peer connectivity fails on symmetric NATs, carrier-grade NAT, and restrictive enterprise firewalls
without a relay. Managed TURN providers cost money or require accounts, undermine the zero-cost/self-hosted goal,
and see relayed metadata. PeerDrop already has a single Linux VM host for Caddy and signaling.

## Decision

Self-host **coturn 4.19.2** from the pinned `coturn/coturn:4.19.2-r0-alpine` image, hardened locally:

- **Authentication:** `use-auth-secret` with a 64–128 hex-character shared secret supplied as a Docker secret file,
  never an environment variable, image layer, or log line. Day 2 signaling will mint short-lived TURN REST
  credentials (`username = <unix-expiry>:<random>`, `credential = base64(HMAC-SHA-1(secret, username))`,
  default TTL 600 s). HMAC-SHA-1 here is required by coturn's TURN REST mechanism and is not application crypto.
- **Network:** `network_mode: host` so relay ports and public-IP advertisement work on the VM. Listens on UDP 3478;
  relay range defaults to UDP 49160–49200, validated within 49152–65535, ordered, and at most 201 ports. TLS/TCP
  listeners and TCP relay are intentionally disabled (`no-tls`, `no-tcp-relay`) until certificate provisioning and
  those transports are verified; `no-multicast-peers` is set.
- **Abuse limits:** `total-quota=64`, `max-bps=5000000`, `stale-nonce`; entrypoint rejects non-public/documentation
  IPv4 addresses for `TURN_EXTERNAL_IP` and validates optional `TURN_PRIVATE_IP` for 1:1 NAT setups. DNS-only realm.
- **Runtime hardening:** the base image's `cap_net_bind_service` file capability is removed by copying the binary
  through a fresh inode during build so coturn can run with `cap_drop: ALL` on unprivileged ports; runs as
  `nobody:nogroup` (65534:65534); read-only root filesystem; tmpfs `/tmp` only; `no-new-privileges`; resource/log
  limits. The entrypoint renders `/tmp/turnserver.conf` under `umask 077` and `exec`s `turnserver`.
- The shared secret is **not yet mounted into signaling**; wiring it into the Day 2 credential minter is an explicit
  prerequisite and must include fail-closed startup validation if TURN is enabled.

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Managed TURN (Cloudflare, Metered, Twilio) | Paid plans, account dependency, vendor sees more metadata; free tiers are limited or time-bound. |
| No TURN (STUN only) | A significant fraction of real networks cannot connect directly, violating the product goal. |
| Open relay (no auth) | Unacceptable abuse and bandwidth risk on a free-tier VM. |
| Long-lived static TURN username/password | Leaks a reusable relay credential to every client; rotation and revocation are hard. |
| TCP/TLS TURN in v1 | Requires domain certificate distribution, extra ports, and dedicated testing; deferred rather than shipped unverified. |

## Consequences

- **Positive:** relay path stays in the operator's trust boundary, no per-minute provider cost, short-lived
  credentials limit abuse, restricted ports/quotas bound bandwidth, and coturn sees only encrypted WebRTC packets.
- **Negative:** the public relay IP is exposed to scanning; some networks that block UDP cannot relay; the host
  must open and firewall UDP 3478 and the relay range; relay traffic counts against the VM's egress quota.
- **Operational:** rotate the shared secret by updating the Docker secret and restarting coturn plus signaling;
  active allocations end immediately on restart. TURN TLS/TCP is a future enhancement with separate review.
- **Verification:** config rendering and negative validation were exercised locally on Day 1; end-to-end relay
  traffic with minted credentials remains unverified until Day 2–4.

## References

- [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) §3.3
- [DEPLOYMENT.md](../DEPLOYMENT.md)
- [THREAT_MODEL.md](../THREAT_MODEL.md) T-08
