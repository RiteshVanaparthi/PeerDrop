# PeerDrop — Operations

- **Status:** Day 1 foundation operations. The service exposes health/readiness endpoints and privacy-safe
  structured logs; it does **not** yet expose metrics, tracing, automated backups, alerting, rate limiting, or any
  session/transfer runtime. Procedures cover the implemented surface and clearly mark future controls.
- **Related:** [DEPLOYMENT.md](DEPLOYMENT.md) · [PRIVACY.md](PRIVACY.md) · [SECURITY.md](SECURITY.md) ·
  [THREAT_MODEL.md](THREAT_MODEL.md) · [OBSERVABILITY.md](operations/OBSERVABILITY.md) ·
  [RUNBOOK.md](operations/RUNBOOK.md) · [BACKUP_AND_RECOVERY.md](operations/BACKUP_AND_RECOVERY.md)

## 1. Service level and operating model

- **Topology:** single Linux VM, Docker Compose project `peerdrop`, services `caddy`, `signaling`, `coturn`.
- **State:** no application database. Rooms (Day 2+) are in-memory only; restart destroys them by design
  ([ADR 0003](adr/0003-in-memory-ephemeral-sessions.md)). Persistent host state is limited to Caddy TLS volumes,
  the host `deploy/.env`, the TURN secret file, and Docker's rotated container logs.
- **Availability target:** **no SLA and no high-availability claim.** Free-tier VMs can be reclaimed, throttled, or
  exhausted; single-host maintenance restarts interrupt setup sessions; v1 has no transfer resumability.
- **SLOs:** none defined yet. Day 1 health checks verify the process responds; they do not measure reliability.

## 2. Health and readiness

| Endpoint | Handler | Behavior | Logging |
| --- | --- | --- | --- |
| `GET`/`HEAD /healthz` | Go signaling | `200 {"status":"ok","service":"peerdrop-signaling"}`. Liveness only: process is running and can serve HTTP. | Successful responses are not logged; non-2xx (`404`/`405`) are logged. |
| `GET`/`HEAD /readyz` | Go signaling | `200 {"status":"ready","service":"peerdrop-signaling","checks":{"signaling":"ok"}}`; during graceful shutdown returns `503 {"status":"not_ready",...,"checks":{"signaling":"draining"}}`. | Same as `/healthz` (successes not logged). |
| `GET /ws` | Go signaling | `403 ORIGIN_NOT_ALLOWED` for missing/invalid/unlisted `Origin`; `501 NOT_IMPLEMENTED` for allowed origin (Day 1). | Rejections logged with allowlisted fields only. |
| `GET /` and assets | Caddy | Serves static build; `/assets/*` missing returns 404; other paths fall back to `index.html`. | Caddy has no access log configured by default. |
| Container healthchecks | Docker | Caddy: `wget -q -O /dev/null http://127.0.0.1:2019/config/` every 30 s. Signaling: `/server -healthcheck=http://127.0.0.1:8080/healthz` every 30 s. A healthcheck failure makes the container `unhealthy`; it does **not** automatically restart it (Docker restart policy reacts only to process exit). Coturn has no Compose healthcheck. | Healthcheck output is visible in `docker inspect` health logs; not application logs. |

Important semantic: `/healthz` says the process is alive, `/readyz` says it is accepting traffic (not draining).
Neither endpoint reports downstream/TURN/WebSocket health; Day 2 must extend readiness/signaling health design
without turning `/healthz` into a deep probe. The frontend's "Signaling online" badge calls `/healthz`; it reflects
only that endpoint.

## 3. Logging

- **Signaling (production):** JSON lines to stderr via `log/slog`, captured by Docker `json-file`. Base fields:
  `time`, `level`, `msg`, `service` (`peerdrop-signaling`). Startup: environment, listen address, **count** of
  allowed origins. Shutdown: timeout, completion/errors. HTTP requests (except successful `/healthz`/`/readyz`):
  `http.method`, fixed `http.route` (`/healthz`, `/readyz`, `/ws`, or `unmatched`), `http.status`,
  `http.response_bytes`, `http.duration_ms`, `client.ip` (immediate remote address). No headers, query strings, raw
  paths, origins, bodies, SDP/ICE, tokens, or file metadata.
- **Development:** human-readable `key=value` text (same allowlisted fields).
- **Caddy:** JSON logs to stdout; no access log directive is configured, so static requests do not produce access
  logs by default. ACME/administrative events appear in container logs.
- **coturn:** `simple-log`, `log-file=stdout` in the rendered `/tmp/turnserver.conf`; container logs show
  allocations and relay events, including client/peer addresses. The shared secret and rendered config are not
  logged.
- **Retention:** Docker `json-file` rotation — `max-size: 10m`, `max-file: 5` per service in production Compose
  (development: `10m` × 3). Oldest logs are discarded; there is no central log archive, no analytics, and no
  external log shipper configured.
- **Never logged:** pairing secrets, E2EE keys, resume tokens, raw invitation URLs, SDP/ICE payloads, WebSocket
  message bodies, TURN credentials/secret, filenames, file hashes/content, raw `transferId` values (planned event
  logging uses a separate random room correlation ID). See [PRIVACY.md](PRIVACY.md) §4 for the normative allowlist.

Example production inspection:

```sh
docker compose --env-file deploy/.env -f deploy/compose.yaml logs --tail=100 signaling
docker compose --env-file deploy/.env -f deploy/compose.yaml logs -f caddy coturn
```

If logs must be forwarded off-host, first update [PRIVACY.md](PRIVACY.md) and [THREAT_MODEL.md](THREAT_MODEL.md):
the current policy assumes logs stay on the operator's host. Redact client IPs if they are not needed.

## 4. Metrics and monitoring (current reality)

- **No metrics endpoint, Prometheus exporter, OpenTelemetry, dashboards, or alerting exist.** The Caddy admin API on
  `localhost:2019` is internal to the container, not published, and does not provide application metrics.
- Available signals today: Docker health status, container state/restart counts, container logs, host resource
  usage (`docker stats`), and external HTTP probes of `/healthz`, `/readyz`, and `/`.
- Recommended Day 1 external checks (provider-level uptime monitor or cron from another host):
  - HTTPS `GET /healthz` returns 200 with expected JSON every 1–5 minutes.
  - HTTPS `GET /` returns 200 and contains `Foundation preview`.
  - TLS certificate expiry > 14 days.
  - UDP 3478 STUN binding reachability from outside (optional, infrastructure only).
- Planned Day 2+ metrics (not implemented; must remain low-cardinality and privacy-safe): active rooms, active
  WebSocket connections, room creates/joins/resumes/expiries, signaling error counts by stable code, rate-limit
  triggers, TURN credential issuances, graceful shutdown duration. No per-user IDs, IP labels, transfer IDs, or file
  metadata. See [OBSERVABILITY.md](operations/OBSERVABILITY.md).

## 5. Routine operations

### 5.1 Daily / weekly checks

- `docker compose --env-file deploy/.env -f deploy/compose.yaml ps` — all containers running; `caddy` and
  `signaling` healthy.
- External `/healthz`, `/readyz`, and `/` checks from the monitoring host.
- `docker stats --no-stream` / host `df -h` — memory/CPU headroom, disk not filling with images/logs.
- TLS certificate expiry (`openssl s_client -connect "$PEERDROP_DOMAIN:443" -servername "$PEERDROP_DOMAIN" </dev/null 2>/dev/null | openssl x509 -noout -dates`).
- Review available container logs for unexpected errors, restart loops, or abuse patterns.
- Apply OS security updates on a planned window and rebuild images for base-image patches (sessions drop).

### 5.2 Deploy / upgrade / rollback

Use [DEPLOYMENT.md](DEPLOYMENT.md) §8–§9. Short version: fetch reviewed commit → run/confirm checks → `docker compose
--env-file deploy/.env -f deploy/compose.yaml up -d --build` → re-run verification checklist. Roll back by checking
out the previous verified commit and rebuilding. Expect brief downtime and loss of in-memory rooms; no database
migrations exist.

### 5.3 Restart behavior

- Restarting `signaling` (`docker compose ... restart signaling`) drops in-flight requests after
  `SHUTDOWN_TIMEOUT` at most, marks `/readyz` draining, and destroys all rooms (none exist in Day 1). Caddy continues
  serving static files; `/healthz` and `/readyz` return 502/503 through Caddy while signaling is down.
- Restarting `caddy` briefly interrupts all traffic and reloads TLS state from `caddy_data`/`caddy_config`.
- Restarting `coturn` drops all relay allocations; clients must create new TURN sessions/credentials. With
  `network_mode: host`, port conflicts (another process on 3478/relay range) will prevent startup.
- Host reboot: Compose services have `restart: unless-stopped`; verify all three services return and `/readyz` is
  ready. Volumes and host files persist.

### 5.4 Capacity and scaling

- Single VM and single signaling process. Compose limits: Caddy 128 MiB / 0.5 CPU / 128 PIDs; signaling 128 MiB /
  0.5 CPU / 64 PIDs; coturn 128 MiB / 0.5 CPU / 64 PIDs. TURN quotas: 64 allocations, 5 Mbit/s aggregate relay rate,
  41 default relay ports.
- Do **not** scale signaling replicas horizontally: rooms are process-local and Caddy proxies to the single
  service name. Scaling requires a shared room store and routing design (not planned for v1).
- Free-tier egress is the usual first limit; TURN relay traffic can dominate. If capacity is exhausted, the service
  should fail clearly; there is no autoscaling or paid overflow by default.

## 6. Abuse response

Day 1 has no WebSocket/session runtime to abuse, and **no application-level rate limiting exists yet** (only HTTP
timeouts, header cap, `MaxHeaderBytes`, and container resource limits). Day 2 adds token-bucket limits and connection
caps. If abuse occurs now (HTTP floods, scanning, ACME account abuse):

1. **Preserve evidence:** capture relevant container logs, timestamps, and traffic summaries before rotating/removing
   them. Do not paste secrets or tokens into tickets.
2. **Contain at the edge/provider:** block abusive source addresses in the VM firewall/security group or provider
   firewall; for sustained L3/L4 floods, use the provider's mitigation or temporarily stop the stack (`docker compose
   ... down`) — free-tier VMs have no built-in DDoS protection.
3. **Reduce exposure:** stop coturn or remove UDP rules if relay abuse is suspected; rotate the TURN shared secret
   (invalidates credentials, terminates allocations); keep signaling unpublished.
4. **Fix and learn:** add/adjust rate limits or blocking rules through code/config, test, deploy, and document the
   incident and residual risk.

Do not rely on blocking by `client.ip` inside signaling in production until trusted-proxy handling exists; today it
would see Caddy's container address (see [SIGNALING_V1.md](protocols/SIGNALING_V1.md) §7).

## 7. Incident response runbook (summary)

Full procedures are in [RUNBOOK.md](operations/RUNBOOK.md). Triage order:

1. **Confirm scope:** external health checks, `docker compose ps`, recent logs, host resources.
2. **Classify:** outage (container/host/TLS), suspected abuse, suspected secret exposure, or data-integrity
   complaint. PeerDrop stores no files or accounts, so "data breach" scope is normally infrastructure credentials,
   TURN secret, or transient metadata/logs.
3. **Contain:** for secret exposure rotate the affected secret immediately (TURN secret, host/SSH keys, ACME
   account). For abuse follow §6. Preserve logs first where feasible.
4. **Eradicate/recover:** redeploy from a verified commit, restore TLS volumes if lost, verify health/headers/ports,
   confirm the fix.
5. **Notify:** if a vulnerability is involved, coordinate through GitHub private vulnerability reporting/security
   advisory; notify users only through repository release notes/channels that actually exist (no email list is
   collected). No regulatory notification promise can be made without deployed user data; reassess if that changes.
6. **Post-incident:** record timeline, impact, evidence, root cause, and follow-ups in the repository (redacted).
   Update threat model/security docs and add regression tests.

## 8. Backup and recovery summary

No backups are configured automatically. The application stores no user files or accounts. Back up only:

- `deploy/.env` and `deploy/secrets/turn_shared_secret` (host files; the secret is required to run TURN and future
  credential minting),
- Caddy named volumes `caddy_data` and `caddy_config` (ACME account, certificates, keys; losing them triggers
  re-issuance and possible ACME rate limits),
- the deployed commit SHA and infrastructure notes (firewall/DNS settings live outside the repo).

Do not back up container logs by default; if doing so, treat them as metadata-bearing (IP addresses, TURN usage) and
apply retention/access controls. Detailed commands and restore scenarios are in
[BACKUP_AND_RECOVERY.md](operations/BACKUP_AND_RECOVERY.md).

## 9. Runbook index

- [OBSERVABILITY.md](operations/OBSERVABILITY.md) — what can be observed today, commands, planned metrics/alerts.
- [RUNBOOK.md](operations/RUNBOOK.md) — step-by-step failure, abuse, rotation, recovery, and release procedures.
- [BACKUP_AND_RECOVERY.md](operations/BACKUP_AND_RECOVERY.md) — what persists, backup commands, restore drills.

## 10. Known operational gaps

- No real deployment, backup drill, load test, or alerting has been executed.
- No metrics/tracing; no log aggregation; no automated certificate-expiry alert (Caddy renews automatically but an
  external check is still recommended).
- No rate limiting until Day 2; no trusted-proxy client-IP handling until Day 2.
- No healthcheck for coturn; UDP/TURN health must be checked externally.
- Signaling readiness does not yet check TURN/secret configuration because signaling does not consume TURN secrets
  yet.
- Single host, single process, in-memory state: no HA, no zero-downtime deploy, no transfer resume.
