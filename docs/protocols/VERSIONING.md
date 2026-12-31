# Protocol Versioning and Compatibility Rules

- **Applies to:** signaling JSON (`v`), DataChannel handshake/control JSON (`v`), binary frames (`version` byte), and the
  cipher-suite identifier bound into the transcript.
- **Current version:** 1. Nothing is deployed; there are no compatibility obligations to earlier drafts.

## 1. Version identifiers

| Layer | Field | v1 value | Mismatch behavior |
| --- | --- | --- | --- |
| Signaling envelope | `v` (integer) | `1` | `error { code: "UNSUPPORTED_VERSION" }`; message rejected, connection kept unless repeated (then close `4004`). |
| DataChannel handshake/control JSON | `"v"` (integer) | `1` | Close DataChannel; local state `FAILED` with `PROTOCOL_VERSION_UNSUPPORTED`. |
| Binary frame | Header byte 0 | `0x01` | Fatal protocol error; transfer aborted. |
| Cipher suite | Transcript field, string | `P256-HKDF-SHA256-AES256GCM` | Handshake abort; no fallback, no downgrade. |

There is no version negotiation in v1. A future version may negotiate only upward: both peers advertise supported
versions in the handshake, the selected version is bound into the transcript, and any failure to agree aborts rather
than falling back to v1.

## 2. Compatibility policy

- **v1 is strict.** Unknown fields, unknown types, unknown enum values, unknown flags, trailing bytes, and duplicate JSON
  keys are rejected. Adding a field is therefore a breaking change and requires a version bump; it cannot be shipped as
  an "optional" addition.
- **Additive-only changes within v1 are not permitted** unless this document is amended first with a concrete
  compatibility analysis and tests proving old and new peers interoperate. The default answer is "new version".
- **Semantic changes** (for example, changing the nonce construction, HKDF labels, transcript layout, chunk size, limits,
  or error-code meaning) always require a version bump, even if the syntax is unchanged.
- **Deployment ordering:** bump docs and fixtures first, implement client support for both versions where feasible, then
  enable the new version server-side. A server must never silently downgrade a client or accept an unknown version.
- **Label stability:** the DataChannel label `peerdrop-transfer-v1` embeds the version. A future version uses its own
  label (`peerdrop-transfer-v2`); a peer that receives an unexpected label closes that channel and does not treat it as
  the transfer channel.

## 3. Change control checklist

Every change that touches the protocol must, in the same pull request:

1. Update [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md) and the relevant file under `docs/protocols/`.
2. Update normative constants in one place in code (no duplicated literal labels/limits across modules).
3. Add or update fixtures covering valid messages, boundary sizes, and every rejection path.
4. Add tests: parsing, canonicalization, round-trip, negative cases, and where cryptography is involved, known-answer
   vectors published in [CRYPTOGRAPHY.md](../security/CRYPTOGRAPHY.md) (or its successor).
5. Update [PROJECT_STATE.md](../../PROJECT_STATE.md) verification evidence and release notes when a release process
   exists.

Shared golden fixtures live under [`packages/protocol/fixtures/`](../../packages/protocol/fixtures/) (seed vectors for
signaling v1 and crypto v1 verified by `services/signaling/internal/protocolfixtures/fixtures_test.go`). Both the
TypeScript and Go test suites must consume these fixture files as runtime parsers are implemented; the frontend must
never import Go code or vice versa.

## 4. Limits and their versioning

Limits that affect frame acceptance are normative: 65,536-byte signaling messages, 64 KiB chunk plaintext, 16 KiB control
plaintext, 64 files, 10 GiB declared total bytes, 64 MiB digest threshold, 64 candidates per direction, and counter
exhaustion at `0xFFFFFFFF`. Tightening a limit is safe only if both endpoints already enforce the new bound; loosening a
limit is a semantic change requiring a version bump. Operators may configure stricter local caps, and the stricter cap
must be visible in behavior (clear error), never by silent truncation.

## 5. Deprecation

When a v2 exists, v1 remains supported until a documented sunset date announced in release notes and enforced by the
server (clients receive `UNSUPPORTED_VERSION` with a human-readable message). No deprecation policy is active for v1
because it is the first version.
