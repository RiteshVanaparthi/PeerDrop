# Architecture Decision Records

Each ADR records a load-bearing decision for PeerDrop: the context that forced a choice, alternatives
considered, the decision, and consequences including what must be revisited.

| ADR | Title | Status | Date |
| --- | --- | --- | --- |
| [0001](0001-go-signaling-service.md) | Go signaling service with a minimal HTTP surface | Accepted; Day 1 slice implemented | 2026-12-31 |
| [0002](0002-browser-webrtc-data-channel.md) | Browser WebRTC DataChannel as the data plane | Accepted; design only | 2026-12-31 |
| [0003](0003-in-memory-ephemeral-sessions.md) | In-memory ephemeral sessions with no persistence | Accepted; design only | 2026-12-31 |
| [0004](0004-self-hosted-coturn.md) | Self-hosted coturn for TURN relay | Accepted; image/config implemented | 2026-12-31 |
| [0005](0005-pairing-e2ee-protocol.md) | Fragment pairing secret plus application E2EE and safety code | Accepted; design only | 2026-12-31 |
| [0006](0006-browser-storage-and-secrets.md) | Memory-only secrets; bounded local staging only | Accepted; design only | 2026-12-31 |
| [0007](0007-zero-cost-single-vm-deployment.md) | Zero-cost single-VM deployment target | Accepted; deployment assets implemented, not deployed | 2026-12-31 |

## Conventions

- ADRs are immutable once accepted. A changed decision is recorded in a new ADR that supersedes the old one.
- "Implemented" in an ADR refers to the repository state recorded in [PROJECT_STATE.md](../../PROJECT_STATE.md);
  ADRs describe intent and consequences, not verification evidence.
- Protocol details live in [PROTOCOL_SPEC.md](../PROTOCOL_SPEC.md); deployment instructions live in
  [DEPLOYMENT.md](../DEPLOYMENT.md).
