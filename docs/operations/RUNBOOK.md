# Operations Runbook

Step-by-step procedures for the PeerDrop single-VM Compose deployment. Commands assume the repository root on the
VM and the stack running from `deploy/compose.yaml`; define a shell alias in your session if convenient:

```sh
COMPOSE="docker compose --env-file deploy/.env -f deploy/compose.yaml"
```

All commands below are written out explicitly to avoid relying on shell state. **Day 1 scope:** no session runtime
or public deployment exists; steps marked *(Day 2+)* are prepared procedures for when those features land and must
be rehearsed before launch.

## 1. Start, stop, restart

```sh
# Validate config before every start
docker compose --env-file deploy/.env -f deploy/compose.yaml config --quiet

# Start/update (rebuild images when code changed)
docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build

# Status and recent logs
docker compose --env-file deploy/.env -f deploy/compose.yaml ps
docker compose --env-file deploy/.env -f deploy/compose.yaml logs --tail=200

# Restart one service (drops signaling rooms / TURN allocations)
docker compose --env-file deploy/.env -f deploy/compose.yaml restart signaling

# Stop without deleting TLS volumes or secret
docker compose --env-file deploy/.env -f deploy/compose.yaml down

# DANGER: also removes caddy_data/caddy_config (TLS account/certs re-issued on next start; ACME rate limits apply)
docker compose --env-file deploy/.env -f deploy/compose.yaml down -v
```

Do not remove `-v` volumes casually; `deploy/secrets/` is a host bind-mounted file and is never removed by Compose.

## 2. Health check failing

**Symptom:** external `/healthz` fails, Docker shows `signaling` unhealthy/restarting, or `/` unreachable.

1. Inspect state:

   ```sh
   docker compose --env-file deploy/.env -f deploy/compose.yaml ps
   docker compose --env-file deploy/.env -f deploy/compose.yaml logs --tail=200 signaling caddy
   ```

2. If signaling exited immediately, look for `configuration error:` (exit code 2) or bind error in logs. Most common
   causes:
   - changed `deploy/.env` with invalid duration/port/origin or production `LOG_LEVEL=debug`;
   - `SIGNALING_LISTEN_ADDR` conflict inside the container (should stay `0.0.0.0:8080` from Compose);
   - malformed `PEERDROP_DOMAIN` causing `ALLOWED_ORIGINS` validation failure or Caddy ACME failure.
   Fix config, then `up -d` (recreate changed service).
3. If the container is running but healthcheck fails, run the probe manually:

   ```sh
   docker compose --env-file deploy/.env -f deploy/compose.yaml exec signaling /server -healthcheck=http://127.0.0.1:8080/healthz
   ```

   Exit code 0 = healthy; non-zero = probe failed (timeout/URL/response mismatch). Check the container's health log:
   `docker inspect --format '{{json .State.Health}}' $(docker compose --env-file deploy/.env -f deploy/compose.yaml ps -q signaling)`.
4. If host port 80/443 conflicts with another process (common on non-fresh hosts), stop the conflicting service; the
   production stack requires ports 80/443.
5. After recovery, confirm external `/healthz`, `/readyz`, `/`.

**Readiness `503 not_ready`:** expected during SIGTERM/graceful shutdown (up to `SHUTDOWN_TIMEOUT`, default 10 s). If
it persists, the process is shutting down or wedged; check logs (`shutdown requested` vs errors) and restart. In
Day 1 there are no WebSocket connections to drain; later, shutdown must close rooms within the budget.

## 3. TLS / certificate problems

**Symptoms:** browser certificate errors, Caddy logs ACME failures, HTTPS unavailable while HTTP returns redirect/404.

1. Confirm DNS: `dig +short "$PEERDROP_DOMAIN"` (or `nslookup`) returns the VM public IPv4 from an external resolver.
   AAAA records pointing elsewhere can break ACME; remove stale AAAA records for IPv4-only hosts.
2. Confirm inbound TCP 80 and 443 are open from the public Internet (ACME HTTP-01/TLS-ALPN need reachability; also
   check provider firewall/NAT).
3. Check Caddy logs for ACME errors/rate limits: `docker compose ... logs --tail=200 caddy`.
4. Verify system clock is accurate (`timedatectl`); large skew breaks ACME/TLS.
5. Inspect `caddy_data` contents if needed:

   ```sh
   docker run --rm -v peerdrop_caddy_data:/data alpine:3.24 ls -la /data/caddy/certificates
   ```

   (Volume names are prefixed by Compose project `peerdrop_`.)
6. If rate-limited by Let's Encrypt, wait for the retry window; avoid repeated manual restarts of Caddy that hammer
   ACME. Staging/custom ACME config is not wired in Day 1; do not add unreviewed Caddyfile directives on the
   production host — change the repository and redeploy.
7. If TLS state is corrupted and must be reset, back up `caddy_data` first, then `down -v` and `up -d --build`,
   accepting certificate re-issuance.

## 4. Coturn startup failure or relay unavailable

**Symptoms:** `coturn` container restarts/exits; logs from entrypoint show `coturn entrypoint:` validation error; STUN
binding fails; clients cannot allocate relay.

1. Read the exact error: `docker compose ... logs --tail=100 coturn`. Entrypoint messages name the invalid field
   without echoing the secret value.
2. Check `deploy/.env`: `TURN_EXTERNAL_IP` must be a **public IPv4** (documentation/private ranges rejected),
   `TURN_REALM` a DNS name, `TURN_MIN_PORT`/`TURN_MAX_PORT` ordered within 49152–65535 with at most 201 ports, and
   `TURN_PRIVATE_IP` valid and different from external when set.
3. Check the secret file: exists at `deploy/secrets/turn_shared_secret`, readable, 64–128 hex characters only
   (`tr -d '\r\n' < deploy/secrets/turn_shared_secret | wc -c`). Regenerate if malformed (see §6).
4. Check host port conflicts on UDP 3478 and the relay range (`ss -lunp | grep -E '3478|4916|49[0-9]{2}'`). Because
   coturn uses host networking, nothing else may bind those ports.
5. Check firewall/security group allows inbound UDP 3478 and relay range from the Internet; outbound UDP must be
   allowed.
6. If direct public IP assignment is unclear, verify the VM's interface address (`ip -4 addr`) and NAT mapping. On
   typical cloud VMs the public IP is NATed: set `TURN_PRIVATE_IP` to the private interface address. Recreate coturn
   after changes: `docker compose ... up -d coturn`.
7. Confirm STUN from an external host (for example `turnutils_stunclient -p 3478 "$PEERDROP_DOMAIN"` if coturn
   clients are installed on a test machine, or a browser ICE check in a lab page). Invalid/missing secret **must**
   prevent startup; if coturn runs with a placeholder, treat it as a bug and stop it immediately.

*(Day 2+)* Once signaling mints credentials, test forced relay (`iceTransportPolicy: "relay"`) with two isolated
browser contexts; verify byte-identical transfer and coturn logs showing allocation without logged credentials.

## 5. Abuse / traffic spike

**Symptoms:** high bandwidth/CPU, egress quota warning, scans/floods, many TURN allocations, reports of abuse.

1. Preserve evidence first if an incident is suspected: copy recent `docker compose ... logs --no-color` for caddy,
   signaling, coturn to a restricted file outside the repo; note timestamps/commit SHA. Do not include secrets.
2. Identify source:
   - signaling/caddy: look for repeated 4xx/5xx, `/ws` rejections, connection counts (`docker stats`, `ss -tn`);
   - coturn: allocation logs, relay usage; `total-quota=64` and `max-bps=5000000` bound per-server usage but 64 ×
     5 Mbit/s is still significant for a free tier.
3. Contain:
   - block offending IPs/CIDRs at the VM firewall or provider firewall/security group;
   - if abuse threatens quota/host, stop the affected service: `docker compose ... stop coturn` (relays drop; core
     static site still works) or `docker compose ... down` for full stop;
   - rotate the TURN shared secret if credential leakage/relay abuse is suspected (§6); this invalidates all
     existing credentials and requires a coturn restart.
4. Do not open additional ports or disable authentication to "work around" limits.
5. After containment, document timeline/impact, adjust limits in code/config with tests, redeploy and monitor.

*(Day 2+)* Rate limits and trusted-proxy IP handling become the primary in-app controls; until then, network-layer
blocking is the only IP-level containment. Never modify signaling to trust arbitrary `X-Forwarded-For` values.

## 6. Secret rotation

### TURN shared secret

1. Generate a new secret without printing it or overwriting atomically in a way that leaves a partial file:

   ```sh
   install -d -m 700 deploy/secrets
   tmp=$(mktemp deploy/secrets/.turn_shared_secret.XXXXXX)
   (umask 077 && openssl rand -hex 32 > "$tmp")
   chmod 600 "$tmp"
   mv "$tmp" deploy/secrets/turn_shared_secret
   ```

2. Restart coturn: `docker compose ... up -d --force-recreate coturn`. Existing allocations end; clients need new
   credentials.
3. *(Day 2+)* Restart signaling too so it reloads the same file-mounted secret; verify health and that new TURN
   credentials work. Until the issuer is wired, only coturn consumes the secret.
4. Verify old credentials fail and no secret appears in logs. Record the rotation time and reason (never the secret).

### Host/SSH keys or ACME account key

- SSH: rotate authorized keys/revoke compromised keys at the provider, restart `sshd`.
- ACME account key (inside `caddy_data`): if exposed, remove `caddy_data` (after stopping Caddy) and let Caddy
  register a new account; expect certificate re-issuance.
- If a signing key for CI/GitHub is exposed, revoke it at GitHub and replace repository secrets/settings. None exist
  in this repository today.

## 7. Host reboot / disk pressure / image rebuild

- **Reboot:** wait for SSH, run `docker compose ... ps`, verify health endpoints and external checks. Volumes and
  `.env`/secret persist; in-memory rooms do not (expected).
- **Disk pressure:** `docker system df`, `df -h`. Safe cleanup: `docker image prune -f` (unused images; do not prune
  volumes), verify log rotation settings, remove old unused build cache with `docker builder prune -f` if builds are
  failing for space. Do not delete `caddy_data`/`caddy_config` or `deploy/secrets/`.
- **Base image patching / CVE response:** update pinned digest/tag in Dockerfile/Compose, rebuild all three images,
  run Trivy (`--ignore-unfixed`, HIGH/CRITICAL) and local gates/CI, deploy during a maintenance window, re-run
  verification. Rebuild regularly even without code changes so `apk upgrade` steps pick up Alpine patches.

## 8. Release / rollback procedure

1. Pick verified commit SHA from `main` (CI green, PR reviewed).
2. On VM: `git fetch --prune && git checkout <sha>`; confirm `git rev-parse HEAD`.
3. `docker compose --env-file deploy/.env -f deploy/compose.yaml config --quiet`.
4. `docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build`.
5. Verify [DEPLOYMENT.md checklist](../DEPLOYMENT.md#8-deployment-verification-checklist) items affected; record SHA
   and date/result in [PROJECT_STATE.md](../../PROJECT_STATE.md) (or the operator's deployment log referencing it).
6. Rollback: `git checkout <previous-verified-sha>`, rebuild with `up -d --build`, re-verify. If rollback follows a
   suspected secret leak, rotate the secret first; rolling back code does not un-leak credentials.

## 9. Log inspection for privacy regressions

After any change or test session (Day 2+ especially):

1. Capture a bounded window of signaling logs around a test transfer.
2. Search for forbidden values known to the test: pairing secret, transfer ID, safety code, SDP snippet, filename,
   chunk plaintext/base64, resume token. None may appear; any hit is a release blocker.
3. Confirm fields are limited to the allowlist in [OBSERVABILITY.md](OBSERVABILITY.md).
4. Confirm browser DevTools network panel shows no pairing secret in requests, no third-party requests, and no
   file bytes sent to `/api/*` or `/ws`.

## 10. What to do if you suspect an incident (checklist)

- [ ] Write down UTC timestamps, commit SHA, observed symptoms, and affected services.
- [ ] Preserve bounded logs (redact any accidental secrets before sharing).
- [ ] Determine whether TURN secret, host keys, ACME keys, or repository/CI credentials could be exposed.
- [ ] Contain: rotate relevant credentials, stop affected service(s), apply firewall blocks.
- [ ] Eradicate: patch code/dependency/config from a reviewed commit; rebuild clean images; do not reuse compromised
      secrets or host state without review.
- [ ] Recover: redeploy, re-run deployment verification, confirm health and clean logs.
- [ ] Notify via the appropriate private/security channel; do not disclose unpatched details publicly.
- [ ] Add regression tests/docs, update [THREAT_MODEL.md](../THREAT_MODEL.md)/[PROJECT_STATE.md](../../PROJECT_STATE.md),
      and hold a blameless review.

## 11. Escalation and contact

This is a volunteer open-source project with no on-call rotation or SLA. The operator of a deployment is
responsible for its monitoring and response. Security reports go through GitHub private vulnerability reporting on
`RiteshVanaparthi/PeerDrop` (see [SECURITY.md](../SECURITY.md)); operational questions can use repository issues
without including secrets or personal data.
