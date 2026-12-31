# PeerDrop Shared Protocol Fixtures

Cross-language golden fixtures for Protocol v1, consumed by both the Go signaling
service (`services/signaling`) and the TypeScript web client (`apps/web`).

- **Normative specifications:** [PROTOCOL_SPEC.md](../../docs/PROTOCOL_SPEC.md),
  [SIGNALING_V1.md](../../docs/protocols/SIGNALING_V1.md),
  [DATA_CHANNEL_V1.md](../../docs/protocols/DATA_CHANNEL_V1.md),
  [CRYPTOGRAPHY.md](../../docs/security/CRYPTOGRAPHY.md).
- **Versioning rule:** unknown fields, types, flags, and enum values are rejected
  in v1. Any change to a fixture that changes wire semantics requires updating
  the normative docs and bumping the version per
  [VERSIONING.md](../../docs/protocols/VERSIONING.md).
- **No real secrets:** every token, key, and SDP sample in `fixtures/` is a
  synthetic, deterministic test vector.

## Files

| File | Purpose |
| --- | --- |
| `fixtures/signaling_v1.json` | v1 signaling limits, canonical/non-canonical token vectors, valid client and server envelopes, raw invalid JSON rejection cases (including duplicate keys and forbidden `inviteSecret` field), allowed error codes, and RFC 6455/application close codes (explicitly excluding reserved code `1004`). |
| `fixtures/crypto_v1.json` | v1 cipher-suite identifier, DataChannel label, exact HKDF/transcript/safety-code labels, frame and manifest size limits, `SHA-256("")` vector, and the `k_safety = 0x00*32` safety-code worked vector (`4347 0540 8899 7530`). |

## Verification

- `services/signaling/internal/protocolfixtures/fixtures_test.go` validates both
  fixture files, canonical base64url round-trips, close-code hygiene,
  `SHA-256("")`, and the HMAC-SHA-256 safety-code vector as part of
  `go test ./...`.
- When the Day 2 signaling parser and Day 3 Web Crypto module land, both Go and
  TypeScript unit test suites must execute every valid and invalid case in these
  files directly.
