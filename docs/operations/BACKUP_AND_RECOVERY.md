# Backup and Recovery

- **Status:** Day 1 foundation. **No automated backups exist** in the repository or Compose stack, and no restore
  drill has been performed on a real VM. This document defines what state exists, what should be backed up, and how
  to recover.
- **Related:** [OPERATIONS.md](../OPERATIONS.md) · [DEPLOYMENT.md](../DEPLOYMENT.md) · [RUNBOOK.md](RUNBOOK.md) ·
  [PRIVACY.md](../PRIVACY.md)

## 1. What state exists

| State | Location | Contains user files/metadata? | Backup needed? |
| --- | --- | --- | --- |
| File contents / manifests / E2EE keys / pairing secrets | User browsers/destinations only; memory | Yes, but never on server | **Never**; server backups must not contain them (they don't) |
| Signaling rooms, tokens | Signaling process memory | `transferId`, hashed resume tokens, SDP/ICE transiently | No; destroyed on restart by design (ADR 0003) |
| TURN shared secret | Host file `deploy/secrets/turn_shared_secret` | No; infrastructure secret | **Yes, protected** (or regenerate on loss and restart TURN; no data loss) |
| Compose environment config | Host file `deploy/.env` | No secrets today (domain, IPs, timeouts) | **Yes** (small; can recreate from notes) |
| Caddy TLS state | Docker named volumes `caddy_data`, `caddy_config` | No user data; ACME account key, certificates, private keys, Caddy config | **Recommended** (loss causes re-issuance; ACME rate limits apply) |
| Repo/commit/deployment notes | Git remote + operator notes | No user data | Git is source of truth; record deployed commit SHA/firewall/DNS settings |
| Container logs (`json-file`) | Docker data dir on host | Can contain source IPs and TURN usage metadata | **Not backed up**; bounded rotation only |
| Caddy/Docker config files inside containers | Built images / Compose | No | Regenerated from repo; no backup |

There is no application database, no uploads directory, no server-side staging, and no session history to back up.
If a future feature introduces persistent server state, this document and [PRIVACY.md](../PRIVACY.md) must be updated
before it ships.

## 2. Backup policy (operator-defined; not automated)

Suggested minimal backup set, stored off-host in an access-controlled location (encrypted if it includes private
keys):

1. `deploy/.env` (contains placeholders replaced with real domain/IP/timeouts; no TURN secret).
2. `deploy/secrets/turn_shared_secret` (if backing it up, encrypt at rest and restrict access; alternatively store
   only the knowledge that it can be regenerated, accepting TURN restart).
3. Caddy volumes `caddy_data` and `caddy_config` (snapshot while Caddy is stopped or quiesced, so certificate/account
   files are consistent).
4. Deployment record: commit SHA, Compose/image build details, DNS records, firewall rules, host provider notes.
5. Optionally `deploy/coturn/entrypoint.sh`/Caddyfile/repo are already in Git; no need to duplicate.

Do **not** include: `node_modules`, build outputs, container logs, Docker build cache, or any browser data.
Backups containing the TURN secret or ACME account/private keys are sensitive: encrypt at rest, limit access, and
define a retention period. No user metadata is required for recovery.

## 3. Creating a backup (example)

Run on the VM as the deployment operator; adjust `BACKUP_DIR` to an encrypted/off-host destination:

```sh
# Shell variables from current deployment
BACKUP_DIR=/secure/backup/peerdrop-$(date -u +%Y%m%dT%H%M%SZ)
install -d -m 700 "$BACKUP_DIR"

# Config files (secret optional/encrypted)
cp -p deploy/.env "$BACKUP_DIR/env"
install -m 600 deploy/secrets/turn_shared_secret "$BACKUP_DIR/turn_shared_secret"

# Quiesce Caddy briefly for a consistent TLS volume snapshot, then restart it
docker compose --env-file deploy/.env -f deploy/compose.yaml stop caddy
docker run --rm \
  -v peerdrop_caddy_data:/source:ro \
  -v peerdrop_caddy_config:/source-config:ro \
  -v "$BACKUP_DIR:/backup" \
  alpine:3.24 sh -c 'tar -C / -czf /backup/caddy-volumes.tgz source source-config'
docker compose --env-file deploy/.env -f deploy/compose.yaml start caddy

# Record deployment metadata (no secrets)
{
  git rev-parse HEAD
  docker compose --env-file deploy/.env -f deploy/compose.yaml ps --format json
  date -u
} > "$BACKUP_DIR/deployment.txt"
```

Encrypt `$BACKUP_DIR` before copying off-host (for example `age` or `gpg` with a key not stored on the VM), verify
the copy, then remove plaintext copies from shared/synced locations. The exact tooling is operator-specific; none is
wired into the repository.

## 4. Recovery scenarios

### 4.1 Signaling container crashed or host rebooted (no data loss expected)

Rooms are gone by design; no restore needed.

1. Ensure Docker is running and stack is up: `docker compose --env-file deploy/.env -f deploy/compose.yaml up -d`.
2. Check `ps`, `/healthz`, `/readyz`, `/`.
3. In-flight setup sessions must be restarted by users with new invitations; this is expected, not a recovery
   failure.

### 4.2 `.env` lost

1. Restore `deploy/.env` from backup or recreate from `deploy/.env.example` with original `PEERDROP_DOMAIN`,
   `TURN_EXTERNAL_IP`, `TURN_PRIVATE_IP` (if applicable), `TURN_REALM`, relay range.
2. Ensure mode `600`; run `config --quiet`; `up -d` to recreate changed services. Re-verify TLS/TURN/health.

### 4.3 TURN secret lost or corrupted

1. If a backup exists, restore `deploy/secrets/turn_shared_secret` (mode 600, dir 700) and restart coturn.
2. If no backup, generate a new secret (§6 of [RUNBOOK.md](RUNBOOK.md)) and recreate coturn; old TURN credentials/
   allocations become invalid (already lost if secret was lost). *(Day 2+)* restart signaling as well so it loads the
   same new secret.
3. Verify coturn starts and STUN/auth path works.

### 4.4 Caddy volumes lost or host rebuilt

1. If restoring: stop stack, restore `caddy_data`/`caddy_config` into Compose volumes (for example create temp
   containers with volumes mounted and extract the archive), then start stack. Restored certs may be reissued if
   expiry is near; Caddy handles it.
2. If not restoring: start stack with empty volumes; Caddy registers a new ACME account and obtains certificates
   for `PEERDROP_DOMAIN`. Confirm DNS/firewall allow ACME before retrying to avoid rate limits.
3. Verify certificate chain, HSTS/CSP headers, `/healthz`, `/readyz`.

### 4.5 Full host loss (rebuild from scratch)

1. Provision a new Linux VM with Docker Engine + Compose v2; configure SSH keys and firewall (TCP 80/443, UDP
   443/3478/relay range).
2. Update DNS A record to the new public IPv4; wait for TTL.
3. Clone repository at the recorded verified commit SHA.
4. Restore `deploy/.env` (updating IPs if changed), restore or regenerate `deploy/secrets/turn_shared_secret`.
5. Optionally restore Caddy volumes, or start fresh and let ACME re-issue.
6. `docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build`.
7. Run the full [deployment verification checklist](../DEPLOYMENT.md#8-deployment-verification-checklist).
8. Record the new deployment state and commit in [PROJECT_STATE.md](../../PROJECT_STATE.md).

No user files need recovery because PeerDrop never stores them server-side. Users with in-progress sessions must
start new sessions. Transfers that were in flight cannot be resumed.

## 5. Recovery objectives

| Scenario | Impact | Target | Verified? |
| --- | --- | --- | --- |
| Signaling process crash | Setup sessions lost; static site/edge unaffected once restarted | Automatic container restart (`restart: unless-stopped`); operator checks health | No real VM test; local restart behavior observed |
| Caddy crash | All traffic interrupted until restart; TLS state persisted in volumes | Automatic restart; check logs/health | Local only |
| coturn crash | Relay allocations dropped; no direct-connection impact | Automatic restart; check UDP/firewall | Local only |
| Host reboot | Brief total outage; state from volumes/host files persists | Services return automatically; verify via checklist | Not tested on a Linux VM |
| Host loss | Total outage until rebuild; no user data at rest to lose | Operator rebuild drill | Not tested |

RPO (recovery point objective): configuration/secret loss is bounded by the operator's backup frequency; there is no
dynamic application data to lose. RTO (recovery time objective): operator-defined; no SLA.

## 6. Restore verification and drills

After any restore, verify:

- [ ] `docker compose ... ps` shows expected services; config valid.
- [ ] Public HTTPS certificate valid for `PEERDROP_DOMAIN`; HTTP redirects to HTTPS.
- [ ] `/healthz`, `/readyz`, `/` match Day 1 expected responses (or current milestone's contract).
- [ ] Security headers and asset 404/SPA fallback behavior unchanged.
- [ ] Coturn running with expected relay range; STUN reachable from outside; no secret in logs.
- [ ] External port scan shows only intended ports; 8080 not reachable.
- [ ] Backups restored with correct permissions (`deploy/.env` 600, secret 600, dir 700) and old copies removed from
      shared locations.
- [ ] Document date, operator, commit SHA, backup source, and any deviations.

Perform a restore drill on a disposable host before relying on backups in an emergency. As of Day 1 **no drill has
been run**; this is a Day 5 / pre-launch prerequisite recorded in [PROJECT_STATE.md](../../PROJECT_STATE.md).
