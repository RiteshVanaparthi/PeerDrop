#!/bin/sh
# Render a hardened coturn configuration from validated environment values and
# a Docker secret, then replace this shell with the TURN server process.
#
# The container runs read-only; only /tmp is writable. The shared secret is
# never written to disk inside the container or echoed to logs.
set -eu
umask 077

fail() {
  printf 'coturn entrypoint: %s\n' "$*" >&2
  exit 1
}

is_ipv4() {
  printf '%s\n' "$1" | awk -F. '
    NF != 4 { exit 1 }
    {
      for (i = 1; i <= 4; i++) {
        if (length($i) < 1 || length($i) > 3) exit 1
        if ($i !~ /^[0-9]+$/) exit 1
        if ($i ~ /^0[0-9]/) exit 1
        if (($i + 0) > 255) exit 1
      }
    }
  '
}

# Rejects loopback, private, link-local, CGNAT, documentation, multicast and
# reserved ranges so placeholder addresses cannot accidentally be deployed.
is_public_ipv4() {
  is_ipv4 "$1" || return 1
  printf '%s\n' "$1" | awk -F. '
    {
      a = $1 + 0; b = $2 + 0; c = $3 + 0
      if (a == 0 || a == 10 || a == 127) exit 1
      if (a == 100 && b >= 64 && b <= 127) exit 1
      if (a == 169 && b == 254) exit 1
      if (a == 172 && b >= 16 && b <= 31) exit 1
      if (a == 192 && b == 168) exit 1
      if (a == 192 && b == 0 && c == 0) exit 1
      if (a == 192 && b == 0 && c == 2) exit 1
      if (a == 198 && (b == 18 || b == 19)) exit 1
      if (a == 198 && b == 51 && c == 100) exit 1
      if (a == 203 && b == 0 && c == 113) exit 1
      if (a >= 224) exit 1
    }
  '
}

is_port() {
  case "$1" in
    ''|*[!0-9]*) return 1 ;;
  esac
  [ "${#1}" -le 5 ] || return 1
  [ "$1" -ge 49152 ] && [ "$1" -le 65535 ]
}

secret_file="${TURN_SHARED_SECRET_FILE:-/run/secrets/turn_shared_secret}"
[ -r "$secret_file" ] || fail "TURN shared secret is not readable at $secret_file"
secret=$(tr -d '\r\n' < "$secret_file")
case "$secret" in
  ''|*[!0-9a-fA-F]*) fail "TURN shared secret must be hexadecimal; generate it with: openssl rand -hex 32" ;;
esac
if [ "${#secret}" -lt 64 ] || [ "${#secret}" -gt 128 ]; then
  fail "TURN shared secret must contain 64 to 128 hexadecimal characters"
fi

realm="${TURN_REALM:-}"
[ -n "$realm" ] || fail "TURN_REALM is required"
[ "${#realm}" -le 253 ] || fail "TURN_REALM must not exceed 253 characters"
case "$realm" in
  *[!A-Za-z0-9.-]*|.*|*.|*..*|-*|*-|*.-*|*-.*) fail "TURN_REALM must be a DNS name without scheme, port or whitespace" ;;
esac

external_ip="${TURN_EXTERNAL_IP:-}"
is_public_ipv4 "$external_ip" || fail "TURN_EXTERNAL_IP must be a public IPv4 address"

private_ip="${TURN_PRIVATE_IP:-}"
if [ -n "$private_ip" ]; then
  is_ipv4 "$private_ip" || fail "TURN_PRIVATE_IP must be an IPv4 address when set"
  [ "$private_ip" != "$external_ip" ] || fail "TURN_PRIVATE_IP must be omitted when it equals TURN_EXTERNAL_IP"
fi

min_port="${TURN_MIN_PORT:-49160}"
max_port="${TURN_MAX_PORT:-49200}"
is_port "$min_port" || fail "TURN_MIN_PORT must be an integer between 49152 and 65535"
is_port "$max_port" || fail "TURN_MAX_PORT must be an integer between 49152 and 65535"
[ "$min_port" -le "$max_port" ] || fail "TURN_MIN_PORT must not exceed TURN_MAX_PORT"
[ $((max_port - min_port)) -le 200 ] || fail "TURN relay range must not exceed 201 ports"

config_file="/tmp/turnserver.conf"
: > "$config_file"

{
  printf 'listening-port=3478\n'
  printf 'min-port=%s\n' "$min_port"
  printf 'max-port=%s\n' "$max_port"
  printf 'fingerprint\n'
  printf 'use-auth-secret\n'
  printf 'static-auth-secret=%s\n' "$secret"
  printf 'realm=%s\n' "$realm"
  printf 'server-name=%s\n' "$realm"
  if [ -n "$private_ip" ]; then
    printf 'external-ip=%s/%s\n' "$external_ip" "$private_ip"
    printf 'relay-ip=%s\n' "$private_ip"
  else
    printf 'external-ip=%s\n' "$external_ip"
  fi
  # TLS/DTLS listeners and TCP relay endpoints are intentionally disabled until
  # certificate provisioning and those transports are part of a verified release.
  printf 'no-tls\n'
  printf 'no-tcp-relay\n'
  printf 'no-multicast-peers\n'
  printf 'stale-nonce\n'
  printf 'total-quota=64\n'
  printf 'max-bps=5000000\n'
  printf 'simple-log\n'
  printf 'log-file=stdout\n'
  printf 'pidfile=/tmp/turnserver.pid\n'
} >> "$config_file"

exec /usr/bin/turnserver -c "$config_file"
