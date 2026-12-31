# PeerDrop — Deployment Guide

- **Status:** Deployment assets (Compose, hardened images, Caddy edge, coturn entrypoint, validation scripts) exist
  and were exercised locally on Windows Docker Desktop with temporary overrides. **No public deployment has been
  performed.** Day 1 has no signaling or transfer runtime; the stack serves the static Foundation preview and live
  health endpoints.
- **Target:** a single Linux VM with a public IPv4 address, Docker Engine with Compose v2, and a domain whose DNS
  points at the VM. Zero-cost providers are acceptable only when they provide those capabilities (see
  [ADR 0007](adr/0007-zero-cost-single-vm-deployment.md)).
- **Related:** [OPERATIONS.md](OPERATIONS.md) · [SECURITY.md](SECURITY.md) · [PRIVACY.md](PRIVACY.md) ·
  [SYSTEM_ARCHITECTURE.md](SYSTEM_ARCHITECTURE.md) §6 · [PROJECT_STATE.md](../PROJECT_STATE.md)

## 1. Architecture recap

`deploy/compose.yaml` defines three services on one host:

| Service | Image / build | Network exposure | Runtime posture |
| --- | --- | --- | --- |
| `caddy` | Built locally from `deploy/caddy/Dockerfile` (Node builds `apps/web`, Go 1.27.5 builds Caddy 2.11.9+peerdrop.1) | Published TCP `80`, `443`, UDP `443` | Read-only rootfs, `cap_drop: ALL` + `NET_BIND_SERVICE`, `no-new-privileges`, tmpfs `/tmp` 16 MiB, volumes `caddy_data`/`caddy_config`, 128 MiB/0.5 CPU/128 PIDs |
| `signaling` | Built locally from `services/signaling/Dockerfile` (distroless static, nonroot 65532) | `expose: 8080` only on private `edge` bridge; **never publish** | Read-only rootfs, `cap_drop: ALL`, `no-new-privileges`, no shell, 128 MiB/0.5 CPU/64 PIDs, graceful stop 15 s, healthcheck via `/server -healthcheck=...` |
| `coturn` | Built locally from `deploy/coturn/Dockerfile` (`coturn/coturn:4.19.2-r0-alpine` + `apk upgrade`, file capability removed) | `network_mode: host` — UDP 3478 and configured relay range directly on host | Runs as `nobody:nogroup` (65534), read-only rootfs, `cap_drop: ALL`, `no-new-privileges`, tmpfs `/tmp` 8 MiB, secret file mount, 128 MiB/0.5 CPU/64 PIDs |

All containers log via `json-file` with `max-size: 10m`, `max-file: 5`. Images are built on the VM from the pinned
Dockerfiles; **no prebuilt registry images, release artifacts, or one-click deploy buttons exist yet.**

> Docker Desktop on Windows/macOS is suitable for development only. Production coturn requires Linux host
> networking, and binding host ports 80/443 fails on hosts where those ports are already occupied (for example by
> Windows' HTTP.sys on this development machine). Real deployment verification on a Linux VM is still required.

## 2. Host requirements

| Requirement | Minimum / expectation |
| --- | --- |
| OS | 64-bit Linux (x86_64 or arm64) with a maintained kernel; automatic security updates recommended |
| Docker | Docker Engine 24+ with Compose v2 plugin and BuildKit; daemon access limited to administrators |
| CPU / RAM | 1 vCPU / 1 GiB host RAM is the design target; Compose caps sum to 384 MiB / 1.5 CPU and 256 PIDs; builds need additional headroom (Node + Go + Caddy compile) |
| Disk | ~3–4 GiB free for OS, images, and build cache; more for logs if abused |
| Network | Public IPv4; inbound TCP 80, 443; inbound UDP 443 (optional HTTP/3), 3478, and `TURN_MIN_PORT`–`TURN_MAX_PORT`; outbound DNS/HTTPS for ACME and outbound UDP for clients |
| DNS | A domain or subdomain (for example a free dynamic-DNS hostname) whose A record points to the VM's public IPv4; Caddy obtains certificates for exactly `PEERDROP_DOMAIN` |
| Access | SSH key-only login; firewall restricting SSH to trusted addresses |
| Time | Accurate system clock (NTP) for TLS validation, TURN credential expiry, and timers |

**1:1 NAT clouds:** if the VM's interface has a private IPv4 (e.g. `10.x.x.x`) while clients reach a different public
IPv4, set `TURN_EXTERNAL_IP` to the public address and `TURN_PRIVATE_IP` to the private interface address so coturn
advertises the correct relay candidate. When the public IPv4 is bound directly to the interface, leave
`TURN_PRIVATE_IP` empty. Do not use documentation, loopback, private, CGNAT, multicast, or reserved addresses for
`TURN_EXTERNAL_IP`; the entrypoint rejects them.

IPv6-only hosts are not supported by this Compose model (IPv4 validation and TURN relay range are IPv4-oriented).
Free-tier egress is finite; TURN relaying counts against it.

## 3. Firewall and ports

| Port | Protocol | Purpose | Exposure |
| --- | --- | --- | --- |
| 80 | TCP | Caddy ACME HTTP challenge and HTTP→HTTPS redirect | Public |
| 443 | TCP | HTTPS/WSS edge | Public |
| 443 | UDP | Caddy HTTP/3 (optional) | Public; clients fall back to TCP if blocked |
| 3478 | UDP | coturn STUN/TURN listener (TLS/TCP TURN disabled in v1) | Public |
| 49160–49200 (default) | UDP | coturn relay allocations; must equal `TURN_MIN_PORT`–`TURN_MAX_PORT` | Public; range validation: within 49152–65535, min ≤ max, at most 201 ports |
| 22 | TCP | SSH administration | Restricted to trusted source IPs; key-only |
| 8080 | TCP | signaling inside Compose network | **Never publish or open in firewall** |

Example firewall policy (adjust to your provider; nftables/ufw/security groups all work): allow TCP 80/443 and UDP
443/3478/49160–49200 from anywhere; allow SSH only from your admin address; default deny inbound; allow outbound
established/related and necessary DNS/HTTPS. Verify from an external network that port 8080 is closed.

## 4. Configuration variables

Create `deploy/.env` from `deploy/.env.example` and replace every placeholder. Restrict permissions
(`chmod 600 deploy/.env`). Variables are read by Compose, not by the browser; `deploy/.env` is git-ignored.

| Variable | Required | Default | Validation / meaning |
| --- | --- | --- | --- |
| `PEERDROP_DOMAIN` | Yes | — | DNS name only (no scheme, path, port). Caddy's site address/ACME identifier; Compose sets `ALLOWED_ORIGINS=https://${PEERDROP_DOMAIN}`. Must be publicly resolvable to this VM for ACME |
| `TURN_EXTERNAL_IP` | Yes | — | Public IPv4; entrypoint rejects private/documentation/reserved/loopback/multicast values |
| `TURN_PRIVATE_IP` | No | empty | Private IPv4 of the VM interface for 1:1 NAT; must be valid IPv4, unequal to external IP when set |
| `TURN_REALM` | Yes | — | DNS name without scheme/port/whitespace (normally `PEERDROP_DOMAIN`) |
| `TURN_MIN_PORT` / `TURN_MAX_PORT` | No | `49160` / `49200` | Integers in `49152–65535`, min ≤ max, span ≤ 201 ports |
| `LOG_LEVEL` | No | `info` | `info`, `warn`, `error` (production rejects `debug` in signaling config validation) |
| `HTTP_READ_HEADER_TIMEOUT` | No | `5s` | Go duration, 1–30 s, must not exceed `HTTP_READ_TIMEOUT` |
| `HTTP_READ_TIMEOUT` | No | `15s` | 1 s–2 m |
| `HTTP_WRITE_TIMEOUT` | No | `30s` | 1 s–2 m |
| `HTTP_IDLE_TIMEOUT` | No | `60s` | 5 s–10 m |
| `SHUTDOWN_TIMEOUT` | No | `10s` | 1 s–2 m; Compose allows 15 s before SIGKILL, so keep ≤ 14 s in practice |
| `MAX_HEADER_BYTES` | No | `16384` | 4096–65536 |

`deploy/.env.example` intentionally contains documentation placeholders (`peerdrop.example.invalid`,
`203.0.113.10`). `docker compose ... config` validates their shape, but starting the stack with them fails:
`TURN_EXTERNAL_IP` is in a rejected documentation range and `.invalid` cannot obtain a certificate.

**Fixed inside `deploy/compose.yaml`:** `PEERDROP_ENV=production`, `SIGNALING_LISTEN_ADDR=0.0.0.0:8080`,
`ALLOWED_ORIGINS=https://${PEERDROP_DOMAIN}`, coturn shared-secret path `/run/secrets/turn_shared_secret`.

**TURN shared secret (never in `.env`, images, git, or logs):** Compose mounts the file
`deploy/secrets/turn_shared_secret` as a secret. Generate it on the VM:

```sh
install -d -m 700 deploy/secrets
(umask 077 && openssl rand -hex 32 > deploy/secrets/turn_shared_secret)
chmod 600 deploy/secrets/turn_shared_secret
```

The file must contain 64–128 hexadecimal characters (optionally with trailing newline stripped by the entrypoint).
Missing, unreadable, non-hex, or wrong-length secrets make the coturn container fail closed. `.gitignore` excludes
`deploy/secrets/`. For Day 2 credential minting, signaling will also need this secret mounted (file-based) with
startup validation; that is not wired yet.

## 5. First deployment (on the VM)

Prerequisites: Docker Engine + Compose v2 installed, repository checked out at the verified commit, DNS pointing at
the VM, firewall configured, `.env` and secret created as above.

```sh
# 1. Validate configuration models before building/starting.
docker compose --env-file deploy/.env -f deploy/compose.yaml config --quiet

# 2. Build images from the pinned Dockerfiles and start detached.
docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build

# 3. Watch startup and certificate issuance (first ACME issuance can take a minute).
docker compose --env-file deploy/.env -f deploy/compose.yaml ps
docker compose --env-file deploy/.env -f deploy/compose.yaml logs -f caddy signaling coturn
```

`/healthz` and `/readyz` can be checked directly on the host (`curl -fsS http://127.0.0.1:8080/healthz` is **not**
published; query through Caddy instead):

```sh
curl -fsS "https://${PEERDROP_DOMAIN}/healthz"
curl -fsS "https://${PEERDROP_DOMAIN}/readyz"
curl -sS -o /dev/null -w '%{http_code}\n' "https://${PEERDROP_DOMAIN}/"
```

Expected Day 1 responses:

- `/healthz` → `200` `{"status":"ok","service":"peerdrop-signaling"}`.
- `/readyz` → `200` `{"status":"ready","service":"peerdrop-signaling","checks":{"signaling":"ok"}}`.
- `/` → `200` HTML containing the "Foundation preview" notice.
- `/ws` with an allowlisted browser `Origin` → `501 NOT_IMPLEMENTED` (JSON); with missing/unlisted `Origin` → `403
  ORIGIN_NOT_ALLOWED`; no WebSocket upgrade exists yet.
- `/assets/<nonexistent>` → real `404` (not SPA HTML).
- TLS certificate issued by ACME for `PEERDROP_DOMAIN`; HSTS, CSP, `X-Content-Type-Options`, `X-Frame-Options`,
  `Referrer-Policy: no-referrer`, COOP/CORP, Permissions-Policy present (see `deploy/caddy/Caddyfile`).
- `/healthz` has security headers and `Cache-Control: no-store`.

Useful management commands (Compose flags omitted for brevity; always pass `--env-file deploy/.env -f
deploy/compose.yaml`):

```sh
docker compose ... ps
docker compose ... logs --tail=200 caddy signaling coturn
docker compose ... restart signaling
docker compose ... down                 # stop/remove containers, keep named volumes and secret
docker compose ... down -v              # also removes caddy_data/caddy_config (TLS state)
```

## 6. Coturn runtime details and verification

- Container starts as `nobody` via `deploy/coturn/entrypoint.sh`, validates env/secret, renders
  `/tmp/turnserver.conf` under `umask 077`, then `exec`s `/usr/bin/turnserver`. Effective hardening: read-only
  rootfs, `cap_drop: ALL`, `no-new-privileges`, tmpfs `/tmp` only, host networking.
- Rendered config sets `listening-port=3478`, `min-port`/`max-port`, `fingerprint`, `use-auth-secret`,
  `static-auth-secret=<from file>`, `realm`, `server-name=<realm>`, `external-ip` (with `/private` variant when
  `TURN_PRIVATE_IP` is set, plus `relay-ip`), `no-tls`, `no-tcp-relay`, `no-multicast-peers`, `stale-nonce`,
  `total-quota=64`, `max-bps=5000000`, `simple-log`, `log-file=stdout`, `pidfile=/tmp/turnserver.pid`.
- Verify the container is up: `docker compose ... ps coturn` shows it running (it has no Compose healthcheck);
  logs should show relay listeners on UDP 3478 and the relay range, with no secret echoed. Check the binary version
  from the build host with `docker run --rm --entrypoint /usr/bin/turnserver peerdrop-coturn:local --version`.
- **No browser can authenticate to TURN yet** because signaling does not mint TURN REST credentials in Day 1. STUN
  discovery and coturn's listener are reachable only after firewall rules allow UDP 3478 and the relay range; an
  unauthenticated STUN binding check (`turnutils_stunclient` or browser ICE with `stun:` URL) is the Day 1
  infrastructure check, not a transfer test.
- UDP-blocked networks cannot relay in v1 (`no-tls`, `no-tcp-relay`). Do not promise universal connectivity.

## 7. Secret rotation and lifecycle

| Secret | Location | Rotation |
| --- | --- | --- |
| TURN shared secret | `deploy/secrets/turn_shared_secret` (host file), mounted `/run/secrets/turn_shared_secret` | Generate a new 64–128 hex-char value atomically (`openssl rand -hex 32` under `umask 077`), update the file, restart coturn and (once wired) signaling. Existing allocations are terminated by the coturn restart; old temporary credentials become invalid because coturn reloads the secret. Until Day 2 wiring exists, signaling has no copy to rotate. |
| TLS certificate/account | Docker volumes `caddy_data`, `caddy_config` | Managed automatically by Caddy/ACME. Back up only as described in [OPERATIONS.md](OPERATIONS.md); losing `caddy_data` causes re-issuance subject to ACME rate limits. |
| `deploy/.env` | Host file, mode 600 | Contains no secret today (domain/IPs/timeouts). Recreate and restart if changed. Never commit. |

Never place the TURN secret in `deploy/.env`, a `VITE_*` variable, the frontend bundle, image layers, command-line
arguments visible in process listings, or logs. The Compose model rejects environment-backed secrets for read-only
services, which is why the file-based secret is used.

## 8. Deployment verification checklist

Record the date, commit SHA, domain (redact secrets), verifier, and the command output for each item. A deployment
is not "verified" until every item is checked on the real VM and this checklist result is recorded in
[PROJECT_STATE.md](../PROJECT_STATE.md).

- [ ] VM is Linux, patched, key-only SSH, firewall restricts SSH; Docker Engine + Compose v2 versions recorded.
- [ ] DNS A record for `PEERDROP_DOMAIN` resolves to the VM public IPv4; propagation checked externally.
- [ ] `deploy/.env` has real domain/IP/realm, mode 600, no secrets; `config --quiet` passes.
- [ ] `deploy/secrets/turn_shared_secret` exists, mode 600 inside mode 700 dir, 64–128 hex chars, not in git.
- [ ] Images built from the recorded commit without errors; Trivy HIGH/CRITICAL (fixable) clean at build time (or
      accepted risks documented in `PROJECT_STATE.md`).
- [ ] `docker compose ... ps` shows all services running; signaling and caddy healthy.
- [ ] Public HTTPS works (`/` 200 HTML), certificate chain valid from an external network, HTTP redirects to HTTPS.
- [ ] `/healthz` and `/readyz` return expected JSON 200 through the public edge; graceful restart temporarily
      shows `503 not_ready` / draining.
- [ ] Security headers present on `/` and `/healthz`; `/assets/<missing>` returns 404; SPA route `/join/example`
      returns `index.html`; `/ws` returns 403/501 per origin policy (Day 1) and later upgrades properly (Day 2+).
- [ ] Port scan from external network shows only TCP 80/443 and UDP 443/3478/relay range open; port 8080 not
      reachable; SSH restricted.
- [ ] Coturn container running with host networking; logs show config loaded without secret exposure; relay port
      range matches firewall and `.env`; STUN binding works externally (`turnutils_stunclient` or equivalent).
- [ ] Coturn negative check on a test host: invalid/missing secret or documentation IP fails closed (no listener).
- [ ] Container state confirms read-only rootfs, dropped capabilities, non-root users, memory/CPU/PID limits, log
      rotation settings, and `no-new-privileges` as defined in Compose.
- [ ] Production logs inspected after test traffic: no pairing secrets, tokens, SDP/ICE, headers, payloads, or full
      invitation URLs; only allowlisted fields.
- [ ] Restart test: signaling restart returns; in-memory setup sessions are expected to drop; `/readyz` recovers.
- [ ] Reboot test: stack comes back via restart policies; TLS volumes and secret persist; health endpoints pass.
- [ ] Backup/restore of `caddy_data` documented and (if backups are enabled) restore tested.
- [ ] Current Day 1 limitation stated in release notes: no live pairing or transfer exists; Day 2+ runtime not yet
      deployed.

## 9. Updating and rollback

1. Fetch and check out the reviewed commit/tag; review changes to `deploy/`, Dockerfiles, and CI.
2. Run local gates (`sh scripts/validate.sh --audit`, E2E) or confirm CI passed for that exact SHA.
3. On the VM: `docker compose ... up -d --build` (Compose rebuilds changed images and recreates changed services).
   Expect brief downtime; signaling rooms are in-memory and do not survive restart.
4. Re-run the verification checklist for anything affected (headers, health, ports, TURN, logs).
5. **Rollback:** check out the previous verified commit, rebuild with `up -d --build`, and re-verify. Certificate
   volumes are unaffected. If a secret was compromised, rotate it as part of the rollback or immediately after.

There is no blue/green or zero-downtime deployment in the single-VM design. Database migrations do not exist.

## 10. What is explicitly not verified yet

- No real Linux VM, public DNS name, ACME-issued certificate, firewall, or external port scan.
- No production Compose stack brought up unchanged on one host: local verification used temporary port overrides
  for Caddy/signaling and separate / temporary Compose overrides for coturn because Docker Desktop cannot provide
  Linux host networking or bind host port 80 there. See [PROJECT_STATE.md](../PROJECT_STATE.md) for the exact local
  evidence and overrides.
- No TURN-authenticated relay session or browser relay path (no credential issuer yet).
- No WebSocket upgrade, session, or transfer to verify end-to-end.
- No backup/restore drill on a real host.
- Image builds and scans were exercised on `linux/amd64` Docker Desktop only.

See the Day 1 local verification record in [PROJECT_STATE.md](../PROJECT_STATE.md) and the step-by-step operations
procedures in [OPERATIONS.md](OPERATIONS.md) and [docs/operations/](operations/).
