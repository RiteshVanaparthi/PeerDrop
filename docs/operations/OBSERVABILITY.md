# Observability Guide

- **Status:** Day 1 foundation. Logs, health endpoints, and Docker container state exist. Metrics, traces, alerting,
  log shipping, and dashboards do **not** exist yet.
- **Related:** [OPERATIONS.md](../OPERATIONS.md) · [PRIVACY.md](../PRIVACY.md) · [SIGNALING_V1.md](../protocols/SIGNALING_V1.md)

## 1. Signals available today

| Signal | Source | How to inspect | Notes |
| --- | --- | --- | --- |
| Signaling liveness | `GET /healthz` | `curl -fsS https://$PEERDROP_DOMAIN/healthz`; Docker healthcheck from inside container | 200 JSON; success not logged. Liveness only. |
| Signaling readiness | `GET /readyz` | `curl -fsS https://$PEERDROP_DOMAIN/readyz` | 503 `draining` during graceful shutdown; not a deep dependency check. |
| Container health/state | Docker | `docker compose --env-file deploy/.env -f deploy/compose.yaml ps`; `docker inspect --format '{{json .State.Health}}' <container>` | Healthcheck failure marks unhealthy; restart policy acts on process exit, not health status. |
| Signaling logs | stderr → Docker `json-file` | `docker compose ... logs --tail=200 signaling`; `docker inspect --format '{{json .LogPath}}'` | JSON in production, allowlisted fields only. |
| Caddy logs | stdout → Docker `json-file` | `docker compose ... logs caddy` | JSON; no access log configured by default (static serving not logged). |
| coturn logs | stdout → Docker `json-file` | `docker compose ... logs coturn` | `simple-log`; includes relay allocation/peer address metadata. No secret. |
| Host resources | Docker/host | `docker stats --no-stream`; `df -h`; `free -m`; `uptime` | Container limits: 128 MiB / 0.5 CPU each, PIDs 128/64/64. |
| TLS certificate | External TLS handshake | `openssl s_client ...` | Caddy renews automatically; expiry check still recommended. |
| Process start/shutdown | Signaling logs | Search for `signaling service starting`, `shutdown requested`, `shutdown complete` | Startup logs `environment`, `listen_addr`, `allowed_origins` count — no origins or secrets. |

## 2. Log field reference (implemented)

**Signaling production JSON fields**

| Field | When | Notes |
| --- | --- | --- |
| `time`, `level`, `msg`, `service` | Every record | `service` is always `peerdrop-signaling`; Go slog uses RFC 3339 timestamps with local/UTC offset as emitted. |
| `environment`, `listen_addr`, `allowed_origins` | Startup | `allowed_origins` is a count, never the values. |
| `shutdown_timeout` | Shutdown requested | Duration string. |
| `http.method`, `http.route`, `http.status`, `http.response_bytes`, `http.duration_ms`, `client.ip` | Non-health HTTP requests and all 4xx/5xx, including `/ws` origin rejection | `http.route` is one of `/healthz`, `/readyz`, `/ws`, `unmatched`. `client.ip` is the immediate TCP peer (in production, Caddy's container IP until trusted-proxy support is added). |
| `error` | Listener bind failure, unexpected server error, graceful shutdown failure, JSON encode failure | Error text; must never include secrets (reviewed in code/tests). |

**Never present (verify in reviews/tests):** request headers, `Origin`, query strings, raw paths/URLs, request/response
bodies, cookies, SDP, ICE candidates, WebSocket messages, pairing secrets, `transferId`, resume tokens, TURN
secret/credentials, file names/sizes, E2EE keys, safety codes. Log fields added in future must be added to this table
and [PRIVACY.md](../PRIVACY.md) first.

## 3. Useful inspection commands

```sh
# Compose shorthand below assumes these flags:
# --env-file deploy/.env -f deploy/compose.yaml

# Service state + health status
docker compose --env-file deploy/.env -f deploy/compose.yaml ps

# Follow signaling logs (JSON lines in production)
docker compose --env-file deploy/.env -f deploy/compose.yaml logs -f --tail=100 signaling

# Count 5xx/4xx/error records in the last 500 lines (host has jq)
docker compose --env-file deploy/.env -f deploy/compose.yaml logs --tail=500 --no-log-prefix signaling \
  | jq -r 'select(.level=="ERROR" or .level=="WARN") | [.time,.level,.msg,.["http.route"],.["http.status"]] | @tsv'

# Direct checks from the VM (through Caddy, not port 8080)
curl -fsS "https://${PEERDROP_DOMAIN}/healthz"
curl -fsS "https://${PEERDROP_DOMAIN}/readyz"

# Certificate expiry summary
openssl s_client -connect "${PEERDROP_DOMAIN}:443" -servername "${PEERDROP_DOMAIN}" </dev/null 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates

# Container resource snapshot
docker stats --no-stream
```

On Windows/Docker Desktop, a local stack uses port overrides (for example
`PEERDROP_DEV_WEB_PORT`/`PEERDROP_DEV_SIGNALING_PORT` for the dev Compose stack or temporary Compose overrides for
the production model); production commands above assume the real VM with ports 80/443.

## 4. Planned observability (Days 2+)

**Metrics (not implemented):** low-cardinality counters/gauges exposed on an internal-only path or sidecar, scraped
only from localhost/trusted network. Proposed names:

- `peerdrop_rooms_active`, `peerdrop_connections_active`
- `peerdrop_room_creates_total`, `peerdrop_room_joins_total`, `peerdrop_room_resumes_total`, `peerdrop_room_expiries_total`
- `peerdrop_signaling_errors_total{code}` with a bounded stable code set
- `peerdrop_rate_limited_total{scope}`
- `peerdrop_turn_credentials_issued_total`
- `peerdrop_shutdown_duration_seconds`

Forbidden metric labels: IP address, `transferId`, `resumeToken`, pairing secret, origin, file metadata, user IDs.
No per-request path labels (route labels are fixed). Metrics must not create unbounded label cardinality.

**Structured WS/room events (planned allowlist):** `session_created`, `peer_joined`, `peer_resumed`, `peer_left`,
`room_expired`, `room_closed`, `signaling_error`, `rate_limited`, `turn_credentials_issued`, `service_shutdown` with
fields: event, random room correlation ID (not `transferId`), role, server state, stable error code, duration, byte
counts as aggregates. Never message payloads, SDP/ICE, tokens, or file metadata.

**Alerts (suggested once running):** external `/healthz` or `/` failure for 3 consecutive checks; `/readyz` non-200
outside deploys; container restart loop/unhealthy; certificate expiry < 14 days; host disk > 85%; sustained CPU >
90% or memory near limit; unexpected TURN egress for the free-tier allowance. All are external/operator-managed for
now; no alertmanager stack is included.

## 5. Log privacy and access

- Logs can contain source IP addresses (via `client.ip`, and coturn allocation logs). Restrict access to the host and
  Docker group; treat downloaded logs as personal/operational metadata.
- Retention is governed by Docker rotation (10 MB × 5 files per container in production). Docker's rotation applies
  per container log file; verify rotation on the VM after launch.
- Forwarding logs to a third-party SaaS changes the privacy posture and is not configured or approved by default.
