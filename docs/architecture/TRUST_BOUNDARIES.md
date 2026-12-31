# Trust Boundaries and Data Flow

- **Status:** Describes the Day 1 implemented system and the Day 2–4 design target. The full threat enumeration is
  in [THREAT_MODEL.md](../THREAT_MODEL.md); this document is the diagram-first companion for architecture reviews.
- **Related:** [SYSTEM_ARCHITECTURE.md](../SYSTEM_ARCHITECTURE.md) · [MODULE_BOUNDARIES.md](MODULE_BOUNDARIES.md) ·
  [PRIVACY.md](../PRIVACY.md)

## 1. Zones

| Zone | Components | Trust level | Persistent data |
| --- | --- | --- | --- |
| User endpoints | Browser tab, selected files, save destination | Trusted for the user's own secrets; script origin and browser must be intact | Only files the user saves; secrets in memory only |
| Public network | Internet between browser, edge, peer, relay | Hostile | None |
| Edge zone | Caddy container, published 80/443 (TCP) and 443/UDP | Operator-controlled; public entry point; serves client code | `caddy_data`, `caddy_config` (certificates/account/config) |
| Private application network | `edge` bridge: Caddy ↔ signaling:8080 | Operator-controlled; signaling not directly published | None (in-memory rooms from Day 2) |
| Relay zone | coturn with host networking | Operator-controlled; public UDP 3478 + relay range; sees ciphertext | No file content; logs simple-log events to stdout |
| Operator host | Linux kernel, Docker daemon, Compose files, `.env`, secret file, logs | Trusted root of deployment | Env/config, TURN secret, rotated container logs |

## 2. Boundary crossings and controls

```
 [Browser A] ──HTTPS/WSS──▶ [Public network] ──TLS──▶ [Caddy edge] ──plain HTTP/WS on private bridge──▶ [Signaling]
      │                                                                                                      ▲
      │◀═══════════════ WebRTC DataChannel (DTLS + app E2EE) ════════════════════════════════════════════════╪═══▶ [Browser B]
      │                                                    │                                                 │
      └──────────── TURN relay over UDP when direct path fails ──▶ [coturn, host network] ── encrypted packets ┘
```

| # | Boundary | Data crossing | Day 1 control | Planned control |
| --- | --- | --- | --- | --- |
| B1 | Browser ↔ edge | Static assets; `/healthz`, `/readyz`; `/ws` attempts; from Day 2 JSON signaling and SDP/ICE | TLS at Caddy; strict CSP/HSTS/headers; origin allowlist on `/ws`; JSON error shapes; no cookies/auth | Same; WSS upgrade only after full validation; rate limits at edge and app |
| B2 | Edge ↔ signaling | HTTP health/readiness, `/ws` upgrade and JSON | Signaling reachable only on private Compose network (`expose`, not `ports`); JSON 404/405; timeouts/header cap; origin re-checked inside signaling | Trusted-proxy config so only Caddy-supplied forwarding headers are trusted for per-IP limits/logs |
| B3 | Browser ↔ signaling (WS) | Room lifecycle, presence, SDP/ICE, resume tokens, TURN credentials (Day 2+) | `/ws` returns 403 for any missing/invalid `Origin`; 501 for allowed origins | Strict schema/size caps, state/role authorization from connection slot, rate limits, no payload logging |
| B4 | Browser ↔ Browser (DataChannel) | Handshake JSON (plaintext until MAC verified), then AEAD-encrypted control JSON and file chunks | No data plane exists | ECDH P-256 + pairing-salt HKDF + confirmation MACs + safety-code confirmation + AES-256-GCM frames; consent gate; strict sequence/length checks |
| B5 | Browser ↔ coturn | STUN/TURN auth and relayed WebRTC packets | Shared-secret auth configured; no credential issuer yet | Short-lived HMAC TURN REST credentials minted only for room members; quotas; restricted relay range |
| B6 | Host ↔ Internet | Published TCP 80/443, UDP 443 (HTTP/3), UDP 3478, UDP relay range | Compose ports; coturn entrypoint rejects placeholder/private public IP; containers read-only/cap-dropped/non-root | Firewall allowlist on VM; re-verify after config changes |
| B7 | Compose/host ↔ containers | Config env, TURN secret file, Caddy TLS volumes | Secret file mount (git-ignored, mode 0600 directory 0700); no Docker socket; read-only rootfs; resource/log limits | Same + secret mounted into signaling in Day 2; rotation procedure |
| B8 | Repository/CI ↔ build artifacts | Source, lockfiles, pinned base images/actions, SBOM-less image builds | Dependabot; SHA-pinned actions and digests; npm audit/govulncheck/gitleaks/Trivy/license checks run in CI; local runs and remote CI run `53013360023` verified | Scheduled rescans, SBOM/provenance, Renovate/Dependabot reviews |

## 3. What each party can observe (design intent)

| Party | Sees | Never sees |
| --- | --- | --- |
| Signaling operator / process compromise | `transferId`, room membership/timing, SDP/ICE, IPs (actual visitor IP only after trusted-proxy work), message sizes, and the raw `resumeToken` at the moment it is issued (only its SHA-256 is retained afterwards) | Pairing secret, E2EE keys, safety code, manifest (names/sizes/MIME), file bytes |
| Edge (Caddy) | TLS metadata, request paths (no fragment), `/healthz` status, WS frame sizes/timing if inspecting proxy | URL fragments, pairing secret, E2EE keys, file plaintext (DataChannel does not pass through Caddy) |
| coturn / network observer | Peer IPs/ports, relay allocation metadata, timing, packet sizes/volume, DTLS ciphertext | Application plaintext, pairing secret, keys, filenames |
| Peer A / Peer B | Files/manifest after consent; each other's network candidates as exposed by WebRTC | Other peer's pairing secret beyond what both already hold (both possess the invite fragment) |
| Hosting provider / host intruder | Network flows, container memory/logs, mounted secrets (TURN secret, TLS keys); with process memory access: in-memory signaling metadata | Persistent file content or manifest (never stored server-side) |

**Correction on resume tokens:** the signaling server necessarily handles the raw `resumeToken` once when issuing it
over TLS; it must store only `SHA-256(resumeToken)` for later comparison and never log the raw value. See
[SIGNALING_V1.md](../protocols/SIGNALING_V1.md) §3.3.

## 4. Trust assumptions that cannot be enforced by code

1. The origin and build pipeline serving the React app are not malicious. Whoever serves the JS can read pairing
   secrets and plaintext before encryption. CSP and supply-chain controls reduce accidental compromise, not a
   malicious origin.
2. Users compare the 16-digit safety code over a channel the attacker does not control when they need protection
   from a link-holding active MITM.
3. TLS/PKI and ACME issuance are sound; the host clock supports certificate and TURN credential expiry.
4. Browsers implement Web Crypto, WebRTC, IndexedDB/OPFS, and File System Access correctly; PeerDrop treats missing
   APIs as unavailable and never polyfills crypto with custom code.
5. The host, Docker daemon, kernel, DNS, and operator credentials are maintained and not compromised.

## 5. Review prompts

When changing a boundary crossing, answer in the PR:

- What new data crosses the boundary, and does it include secrets or file metadata?
- Which component authorizes it (connection slot? origin? user consent?), and what happens on validation failure?
- Is it logged? If yes, under which allowlisted field names, and for how long?
- Does a test fail if a payload/token/header leaks into logs or storage?
- Does the change alter [THREAT_MODEL.md](../THREAT_MODEL.md), [PRIVACY.md](../PRIVACY.md), or [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md)?
