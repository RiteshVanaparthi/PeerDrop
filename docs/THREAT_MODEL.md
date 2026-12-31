# PeerDrop — Threat Model

- **Last reviewed:** 2026-12-31 (Day 1 foundation)
- **Next review:** before Day 2 signaling merge (rate limits, trusted-proxy IP handling, TURN credential issuance), before Day 3 crypto merge, before any public deployment, and after any incident or architecture change.
- **Owner:** repository maintainer. **Method:** asset/actor/trust-boundary analysis with threat enumeration mapped to controls and residual risk. This is an engineering threat model, not a penetration test or certification.
- **Companion documents:** [SYSTEM_ARCHITECTURE.md](SYSTEM_ARCHITECTURE.md) · [PROTOCOL_SPEC.md](PROTOCOL_SPEC.md) · [CRYPTOGRAPHY.md](security/CRYPTOGRAPHY.md) · [SECURITY.md](SECURITY.md) · [PRIVACY.md](PRIVACY.md)

## 1. Scope and system model

In scope: the React client, Go signaling service, WebRTC/TURN connectivity, coturn configuration, Caddy edge,
container images, deployment secrets, CI pipeline, and repository.

Out of scope (assumed trusted or outside our control): user devices, operating systems, browsers, browser extension
integrity, the CA/PKI ecosystem, GitHub as source host, Docker Hub/registries, the cloud/DNS provider, and the physical
security of the operator's machine.

Baseline data flow:

- **Control plane:** browser ⇄ HTTPS/WSS edge (Caddy) ⇄ Go signaling (private network).
- **Data plane:** browser ⇄ browser over WebRTC DataChannel (DTLS), directly or relayed by coturn.
- **Application layer:** E2EE handshake and AES-256-GCM frames over the DataChannel (designed, not implemented in Day 1).

## 2. Assets

| Asset | Why it matters | Where it may exist |
| --- | --- | --- |
| File contents | Confidential user data; the primary privacy promise. | User device and browser memory / chosen save destination; in transit only as ciphertext over the DataChannel; TURN relays ciphertext. Never on signaling. |
| Manifest metadata (names, sizes, MIME hints, file count) | Reveals business/personal context. | Browser memory; encrypted inside DataChannel frames. Not sent to signaling or logs. |
| Pairing secret | Capability that gates key derivation; leaking it lowers MITM resistance to safety-code comparison only (still no passive decryption). | Invite URL fragment and browser memory only. Never sent to the server or persisted. |
| E2EE keys, transcript, nonces, confirmation MACs | Compromise breaks confidentiality/integrity. | Browser memory only; derived via Web Crypto. |
| Session integrity and consent | Users must know what they receive and who they talk to. | Client state machines; signaling room state; authenticated control messages. |
| TURN shared secret and temporary credentials | Unauthorized use turns coturn into an open relay (bandwidth abuse). | Secret file mounted only into coturn today; must extend to signaling in Day 2 without exposing it to browsers. Temporary credentials only in server/browser memory. |
| Availability and capacity | Free-tier quotas are small; abuse or bugs can exhaust them. | Signaling process, TURN bandwidth, VM CPU/RAM, free-tier egress. |
| IP addresses and connection metadata | Network-level privacy and abuse handling. | Edge/signaling/TURN memory and logs; peers via WebRTC candidates. |
| Source code, build pipeline, images | Compromise undermines everything downstream. | Git repository, CI, registries. |

## 3. Actors and trust assumptions

| Actor | Trust level | Capabilities assumed |
| --- | --- | --- |
| Sender (room creator) | Legitimate, semi-trusted | Controls their own files and browser; may be malicious toward the receiver or server. |
| Receiver (joiner) | Legitimate, semi-trusted | Controls their browser and save destination; may be malicious toward the sender. |
| Signaling operator / server compromise | **Untrusted for confidentiality** | Sees all signaling messages, room state, source IPs; can tamper with signaling; cannot see DataChannel unless also MITM with invite secret. |
| Network attacker (passive) | Untrusted | Reads links on the wire; TLS protects transport; ciphertext otherwise opaque. |
| Network attacker (active / MITM) | Untrusted | Can tamper with DNS/edge? (TLS/cert validation limits this), signaling, or invite possession; application E2EE + safety code are the defense. |
| TURN relay / coturn observer | Untrusted for content | Sees endpoints, ports, timing, volume of relayed WebRTC packets; cannot read application plaintext. |
| Unauthenticated internet client | Hostile | Scans, floods, malformed HTTP/WebSocket/STUN/TURN traffic, attempts third-party joins, tries to abuse the relay. |
| Malicious peer in a session | Hostile within protocol limits | Sends malformed SDP/ICE/frames, oversized or inconsistent manifests, weird file names, hostile timing, tries to exceed permissions or exhaust memory. |
| Compromised dependency / build pipeline | Critical | Can inject code into the client bundle or server binary; outside what the protocol alone can defend. |
| Host intruder / co-tenant | Critical | Can read process memory, mounted secrets, container volumes; host hardening and patching are the mitigation. |

Key assumptions:

1. TLS between browser and edge is valid (ACME-issued certificate for the configured domain) and the browser enforces it.
2. Web Crypto and WebRTC implementations in supported browsers are correct and use a secure context.
3. The application origin and the deployed build are not malicious; whoever controls the origin controls the client code and could defeat client-side encryption.
4. Users who need protection against an active attacker who also holds the invitation link actually compare the safety code over an independent trusted channel.
5. The host kernel, Docker daemon, time source (for TURN credential expiry), and DNS are reasonably maintained.

## 4. Threat register

Status legend: **Active** = control exists in Day 1; **Planned** = designed/specified for later milestones and not yet in force; **Partial** = some preventive layer exists, others planned; **Accepted** = residual risk not fully mitigated.

| ID | Threat | Assets | Mitigations (status) | Residual risk |
| --- | --- | --- | --- | --- |
| T-01 | **Room/invite guessing or enumeration.** Sequential IDs or short codes let strangers find sessions. | Session integrity, consent, availability. | 256-bit CSPRNG `transferId` and `pairingSecret` (implemented codec); canonical 43-char validation (implemented); short TTL and join throttling (planned); generic error texts (planned). | Invite links leak through chat history, screenshots, or shoulder-surfing. Anyone with the full link is a legitimate bearer. |
| T-02 | **Slot squatting or blocking with a known `transferId`.** Server-side observer or leak joins as receiver first. | Availability, consent flow. | Pairing secret never sent to server, mixed into HKDF salt; attacker without it cannot derive keys or produce valid confirmation MACs, so handshake fails (planned, Day 3). 30 s resume grace and TTL bound abuse (planned). | Attacker with `transferId` can occupy the receiver slot and cause a failed/denied session until it expires. No cryptographic fix without changing the server-visibility tradeoff; accepted as DoS. |
| T-03 | **Active signaling MITM.** Server relays its own SDP/keys to each side. | Confidentiality, integrity, peer authentication. | Application ECDH + pairingSalt + confirmation MACs: attacker without pairing secret fails immediately (planned). Safety code compared out-of-band detects an attacker who has the invite link but not the trusted channel (planned, mandatory user confirmation UI). Explicit transcript binding and fixed suite prevent downgrade (specified). | If users skip comparing the safety code, an invite-holding MITM succeeds. Users may be social-engineered. Not yet implemented. |
| T-04 | **Signaling/turn operator reads or logs content.** | File contents, manifest metadata, pairing secret, keys. | Data plane never traverses signaling; pairing secret never sent; manifest/content only in AES-GCM frames (planned). Server log allowlist: no bodies, headers, query strings, SDP/ICE, tokens, keys, filenames (implemented for Day 1 logs; extended policy in OPERATIONS). | Signaling still sees `transferId`, timing, message sizes, source IP (or proxy IP), and SDP/ICE content in memory. TURN sees traffic volume/timing and peer endpoints. |
| T-05 | **Malicious peer sends hostile data.** Oversized/malformed frames, bogus manifest, path traversal names, HTML/script names, chunk floods. | Receiver device, integrity, UX. | Strict schema/byte validation and size caps (specified); text-only rendering, no `dangerouslySetInnerHTML` anywhere (implemented practice, CSP `script-src 'self'`); filename sanitization and save-layer path rules (specified); receiver consent gate (specified); AEAD/sequence/counter enforcement (specified). | Browser zero-days from rendering huge files or malicious content after the user chooses to open a saved file. User-opened files are outside protocol control. |
| T-06 | **Replay, duplication, reordering, tampering of frames.** | Integrity, consent. | Per-direction AES-GCM keys, deterministic nonces with strict `seq` counter, header as AAD, fatal failure rule, ordered reliable DataChannel (all specified). | Implementation defects before Day 4 tests; no independent audit yet. |
| T-07 | **Resource exhaustion / flooding.** HTTP/WS floods, room churn, huge manifests, unbounded buffering. | Availability, operator cost. | HTTP timeouts, header cap, body-less GET endpoints (implemented); container CPU/RAM/PID limits + log rotation (implemented); WS read limits, message-size caps, rate limits, room/connection caps, backpressure, manifest caps (planned Day 2–4). | Free-tier VM can still be saturated by volumetric L3/L4 attacks; no upstream CDN/WAF in $0 baseline. Signaling is a single process with no HA. |
| T-08 | **TURN open relay / bandwidth abuse.** Attackers use coturn to relay arbitrary traffic or exhaust egress. | Availability, cost, reputation. | Shared-secret authentication (`use-auth-secret`), 64–128 hex-char secret in file-mounted Docker secret, `no-multicast-peers`, `no-tcp-relay`, `no-tls` (until certified), relay ports restricted to 49160–49200 UDP (configurable, validated ≤ 201 ports in 49152–65535), `total-quota=64`, `max-bps=5000000`, non-root nobody, `cap_drop: ALL`, read-only rootfs (implemented and tested for config/runtime). Short-lived credentials minted by signaling (planned Day 2; not yet issued). | Anyone with the shared secret or a valid temporary credential within TTL can consume quota. UDP listener on 3478 is publicly reachable (required for TURN) and can be scanned. No TCP/TLS TURN fallback yet, so restrictive UDP-blocked networks cannot relay. Credential issuance requires extending the secret to signaling (Day 2 threat review). |
| T-09 | **Secret leakage through repo, logs, browser storage, or URL handling.** | Pairing secret, TURN secret, keys, resume tokens. | Secrets git-ignored; only templates committed; gitleaks + CI secret scan (verified locally and in GitHub Actions run `53013360023`, including full-history scan); pairing secret in fragment only, stripped with `replaceState` before network (implemented helper + tests); `Referrer-Policy: no-referrer`; no logging of headers/URLs (implemented); no third-party scripts/fonts (implemented). | Browser history/sync, chat backups, and screenshots may retain the invite link before/after use. Operators could misconfigure debug logging on the host. |
| T-10 | **Supply-chain compromise.** Malicious dependency, image, action, or upstream release. | Everything. | Lockfile + exact version pins, npm audit, govulncheck, license policy, Trivy scans (verified locally and in GitHub Actions run `53013360023` on Day 1); CI action SHAs pinned; base images pinned by multi-arch digest; Caddy rebuilt from pinned source with patched modules; coturn `apk upgrade`; Dependabot config; minimal dependency surface (Go stdlib only; no crypto libraries). | A compromised maintainer account or upstream release that passes tests can still ship malicious code. No SBOM, signing, or provenance attestation yet. Images rebuild needed for future base CVEs. |
| T-11 | **Origin or edge compromise / misconfiguration.** Attacker serves modified JS, disables TLS, leaks headers. | All client-side secrets and plaintext. | Strict CSP, HSTS, COOP/CORP, Permissions-Policy, no `Server` header (implemented in Caddyfile); Caddy read-only with dropped caps; automatic HTTPS; no admin API published; security headers on signaling responses (implemented). | A compromised Caddy host, DNS, ACME account, or origin build can serve malicious JavaScript and defeat E2EE. No SRI can protect a self-hosted SPA. Accepted; disclosed in UI. |
| T-12 | **IP address and metadata exposure.** | User privacy. | Privacy policy discloses what each party sees; no analytics/cookies; CSP blocks external connections; WebRTC uses configured ICE servers only (planned). | Peers and TURN servers can observe IP addresses/ports; signaling sees connection IPs (or proxy IP). PeerDrop is not anonymous. |
| T-13 | **Unsafe handling of received files.** Auto-open, auto-download, inline rendering of HTML/SVG. | Receiver device. | No auto-accept/auto-open (design); names rendered as text only; downloads user-initiated; `Content-Disposition`/inline rendering never used server-side (no upload); CSP on app origin; `X-Content-Type-Options: nosniff`. | User may open a malicious file after saving; OS/browser protections apply. Server-side scanning is out of scope by design. |
| T-14 | **Container escape / host compromise.** | Host, secrets, all sessions. | Distroless non-root signaling, read-only rootfs, `cap_drop: ALL`, `no-new-privileges`, no Docker socket mounts, PID/CPU/memory limits; coturn runs as `nobody` without file capabilities and with read-only rootfs; Caddy keeps only `NET_BIND_SERVICE`; Docker secrets mounted read-only (implemented). | Kernel/Docker daemon vulnerabilities, host misconfiguration, or weak SSH keys could compromise the host and all mounted secrets. Host patching and key-only SSH are operator duties. |
| T-15 | **Signaling process compromise or restart.** Attacker gains code execution or kills the service. | Availability, in-memory metadata. | No persistent storage of rooms/files; restart destroys rooms (fail-closed, nothing to exfiltrate at rest); container non-root/read-only; config fail-closed; graceful shutdown (implemented). | Complete loss of active setup sessions; in-memory SDP/ICE/tokens exposed if process memory is read. No HA in $0 baseline. |
| T-16 | **Protocol confusion / downgrade.** | Integrity, all guarantees. | Strict versions, unknown fields/types rejected, suite bound into transcript, fixed DataChannel label, fail-closed `501` until signaling ships (specified/implemented for Day 1 surface). | Future version negotiation must be reviewed against downgrade; test vectors required. |
| T-17 | **Capacity exhaustion on free tier.** | Availability, user trust. | Conservative quotas, limits, zero-cost caveats across docs/README/UI; no uptime promise. | Free resources can be reclaimed, throttled, or exhausted. Accepted. |
| T-18 | **Misconfigured TURN/ICE exposure of internal services.** | Host/network. | coturn host network publishes only 3478/udp and relay range; Caddy publishes 80/443; signaling only `expose`d on private bridge; TURN external IP validation rejects private/documentation placeholders (implemented and negatively tested). | Operator may open extra firewall ports or set `TURN_PRIVATE_IP` incorrectly, breaking relay or exposing wrong endpoints. |

## 5. Accepted residual risks (current)

1. **No application E2EE exists yet.** Day 1 has no transfer path at all; the E2EE design becomes real only on Day 3.
2. **Compromised origin/build/dependency** defeats client-side cryptography; accepted with disclosure and supply-chain controls.
3. **No anonymity:** IPs are visible to peers, relays, and (directly or via proxy) the serving infrastructure.
4. **Free-tier infrastructure** provides no SLA and limited DDoS/egress protection.
5. **No independent security audit or penetration test** has been performed.
6. **Per-IP controls in production currently see the Caddy proxy address**, because signaling uses `RemoteAddr` only and the proxy network is shared. Day 2 must add trusted-proxy handling before relying on source IPs for rate limits or logs.
7. **TURN credentials are not yet minted by signaling**; coturn is authenticated and hardened, but no browser can obtain credentials until Day 2.
8. **TURN TLS/TCP relay is disabled** (`no-tls`, `no-tcp-relay`). Networks that block UDP cannot use the relay in v1.

## 6. Security control status (summary)

| Control area | Day 1 | Planned |
| --- | --- | --- |
| Config validation / fail closed | Implemented + tested | Extend to Day 2 limits and TURN config |
| Origin allowlist | Implemented + tested on `/ws` | Enforce during WS upgrade/session runtime |
| HTTP security headers, CSP, HSTS | Implemented in Caddy and signaling | Re-verify after any route change |
| Container hardening | Implemented, runtime-tested (signaling, coturn) | Re-scan each release; SBOM/provenance |
| Coturn auth/quotas/ports | Implemented config renderer + negative tests | Short-lived credential minting; expiry test |
| Log privacy allowlist | Implemented for current HTTP surface | Event allowlist for WS/rooms |
| Invitation secret handling | Implemented helper + tests | Wire into join route |
| E2EE handshake, safety code, framing, consent | None (specified) | Days 3–4 with vectors and negative tests |
| Rate limiting / abuse controls | None (HTTP timeouts/header caps only) | Day 2, with trusted-proxy IP policy |
| Secret/dependency/image scanning | Local scans PASS; remote CI run `53013360023` PASS | Scheduled rescans, SBOM/provenance, Dependabot review cycles |

## 7. Review log

| Date | Change | Reviewer |
| --- | --- | --- |
| 2026-12-31 | Initial threat model for Day 1 foundation; documents implemented controls, design-target mitigations, and residual risks T-01…T-18. | Repository maintainer (AI-assisted draft; not an independent review) |
