# ADR 0006 — Memory-only secrets; bounded local staging for files

- **Status:** Accepted. Invitation helper and capability detector implemented; storage/staging runtime is a
  Day 4 target.
- **Date:** 2026-12-31

## Context

Browser storage persists across tabs, crashes, extensions, and shared devices. PeerDrop handles two kinds of local
data with opposite needs: secrets that must disappear quickly, and large received files that cannot always be
buffered in memory. The product promises no server-side storage; local behavior must be equally careful and
explicit.

## Decision

1. **Secrets are memory-only.** The pairing secret, `resumeToken`, ECDH private keys, derived AES/HMAC keys,
   transcripts, safety-code seed, and decrypted control messages are never written to cookies, `localStorage`,
   `sessionStorage`, IndexedDB, Cache Storage, OPFS, service workers, logs, analytics, or crash reports. Reload or
   tab close discards them; the user starts a new session. (Implemented helper: fragment parsed into memory and
   stripped from history via `replaceState`; see [invitation.ts](../../apps/web/src/features/pairing/invitation.ts).)
2. **IndexedDB only for non-secret local bookkeeping** (planned): schema version, user preferences, cleanup
   markers for interrupted staging. No file contents, manifests, tokens, or keys. All entries must be inspectable
   by tests and purgeable through a "clear local data" path.
3. **File data stays local and bounded.** The preferred path is direct-to-disk streaming with the File System
   Access API when available and the user grants a destination. Otherwise, receive into the Origin Private File
   System (OPFS) when available (browser-chosen local origin storage, cleared on completion/cancel/failure and by a
   startup cleanup sweep). If neither is available, use a memory-bounded Blob/download fallback with an explicit size
   warning and user confirmation before accepting. No approach silently buffers arbitrary sizes in RAM.
4. **Cleanup is idempotent:** abort writers, clear OPFS staging, revoke object URLs, close DataChannel/peer
   connection, drop key references, best-effort overwrite mutable byte buffers. JavaScript cannot guarantee physical
   memory zeroization; docs and UI do not claim it.
5. **No auto-open/auto-preview:** received files are saved only through a user action; names are rendered as text
   and sanitized by the save layer (no server-side Content-Disposition or upload path).

## Alternatives considered

| Alternative | Why not chosen |
| --- | --- |
| Persist session/keys to IndexedDB for reload resume | Turns bearer secrets into durable at-rest capabilities; needs encryption/OS keystores and a re-keying design; out of scope for v1. |
| Store all incoming files as Blobs in memory | Large transfers crash tabs or exhaust mobile memory. |
| Service worker streaming download | Complex lifecycle and browser inconsistencies; still creates local persistent storage the user must manage. |
| Rely solely on File System Access | Not available in Firefox/Safari; optional capability detection already treats it as optional. |
| Server-side temporary storage | Violates core privacy promise and adds cost/liability. |

## Consequences

- **Positive:** no durable credential theft target; reload/tab close is safe by default; large-file path scales
  with local storage rather than RAM where supported; storage behavior can be explained truthfully per browser.
- **Negative:** users cannot resume after refresh or crash; OPFS/IndexedDB quotas are browser-managed and can be
  evicted; fallback downloads require memory roughly proportional to file size and must warn/limit honestly.
- **UX obligations:** capability detection reports OPFS and File System Access as optional; future accept flow must
  show which destination path is used, and completion must not imply persistence on a server (there is none).
- **Test obligations:** storage access tests with spies proving secrets are never written, cleanup tests across
  cancel/failure/completion, and save-layer filename sanitization tests (Days 3–4).

## References

- [PRIVACY.md](../PRIVACY.md) §6
- [UI_DESIGN_SYSTEM.md](../UI_DESIGN_SYSTEM.md)
- [browserCapabilities.ts](../../apps/web/src/lib/browserCapabilities.ts)
