# Browser and Platform Compatibility

- **Status:** Day 1 foundation. Only the landing shell and capability detector exist; no two-peer transfer can be
  exercised yet. This table records what was actually tested and avoids claims beyond that evidence.
- **Related:** [PRD](PRD.md) · [UI design system](UI_DESIGN_SYSTEM.md) · [SECURITY_TESTING.md](security/SECURITY_TESTING.md) ·
  [PROJECT_STATE.md](../PROJECT_STATE.md)

## 1. Summary

| Browser / platform | Day 1 shell | Capability detection unit-tested | Full transfer (Days 3–4) | Claim |
| --- | --- | --- | --- | --- |
| Chromium (Playwright 1.66.1 bundled, Linux CI target / Windows local) | **Tested** — 1 Playwright E2E spec passes locally | Yes (jsdom unit tests) | Not implemented | **Tested for Day 1 shell only** |
| Google Chrome (stable desktop) | Same engine as Chromium; not separately tested | Shared code path | Not implemented | Not separately verified |
| Microsoft Edge (stable desktop) | Not tested | Shared code path (Chromium) | Not implemented | Untested |
| Mozilla Firefox (desktop) | Not tested | Shared code path, different engine | Not implemented | **Untested; not claimed supported** |
| Apple Safari (macOS desktop) | Not tested | Shared code path, different engine | Not implemented | **Untested; not claimed supported** |
| Safari / Chrome / Firefox on iOS/iPadOS | Not tested | Not tested on device | Not implemented | **Unsupported/untested; browser WebRTC and storage quirks unverified** |
| Chrome on Android | Not tested | Not tested on device | Not implemented | **Untested** |

CI installs Playwright Chromium on Ubuntu and runs the single shell spec; GitHub Actions run `53013360023` passed
all six CI jobs, including that Chromium E2E job, on commit `4b698fa` (see [PROJECT_STATE.md](../PROJECT_STATE.md)).
Local E2E ran on Windows with Git Bash, Node 24.13.1, and Go 1.27.5.

## 2. Required browser capabilities

The app's capability detector (`apps/web/src/lib/browserCapabilities.ts`) reports seven items; five are required
for a future session:

| Capability | Required? | Detection today | Needed for |
| --- | --- | --- | --- |
| Secure context (`window.isSecureContext`) | Yes | Strict boolean `true` | Web Crypto (`crypto.subtle`), WebRTC, service-worker-free secure APIs; `https://` or `http://localhost` only |
| WebRTC DataChannel | Yes | `RTCPeerConnection` is a function and `RTCPeerConnection.prototype.createDataChannel` is a function | Data plane (`peerdrop-transfer-v1`) |
| Web Crypto | Yes | `crypto.subtle.encrypt`, `decrypt`, `deriveBits` are functions and `crypto.getRandomValues` is a function | ECDH P-256, HKDF-SHA-256, AES-256-GCM, CSPRNG |
| IndexedDB | Yes | `indexedDB` is defined and non-null | Planned non-secret local bookkeeping / recovery markers |
| File & Blob API | Yes | `File`, `Blob`, `ArrayBuffer` are functions | Reading selected files, bounded download fallback |
| Origin Private File System | No (optional) | `navigator.storage.getDirectory` is a function | Optional local staging for partial files |
| File System Access (direct-to-disk save) | No (optional) | `showSaveFilePicker` is a function | Optional streaming write to a user-chosen destination |

Implementation notes and limits:

- Detection is **API presence**, not a behavioral guarantee. A browser or embedded webview exposing a partial API
  may still fail during a real handshake or write; every failure path must surface safely. The required list is a
  readiness gate for future sessions, not proof of support.
- The current detector checks `subtle.encrypt`, `decrypt`, and `deriveBits`; the planned runtime also needs
  `sign`/`verify` (or `deriveKey`/HMAC) and `generateKey`. Before Day 3, extend detection to the exact methods the
  crypto module uses and document browser quirks. This is a known gap in the readiness check.
- `deriveBits` support for ECDH/HKDF and AES-GCM are standardized in current evergreen browsers, but cross-browser
  behavior must be verified with the Day 3 vectors before making compatibility claims.
- File System Access is Chromium-only today; OPFS is broader but has storage quota/eviction differences. On
  browsers without either, the planned fallback is memory-bounded Blob/download with an explicit warning.
- Browsers that block third-party contexts, disable WebRTC via policy, or run in private modes with restricted
  storage/IndexedDB may report missing capabilities or fail at runtime; users see a clear missing-capability note.
- No browser extension or native install path exists.

## 3. Network and platform requirements

| Requirement | Detail | Verification status |
| --- | --- | --- |
| HTTPS origin (or localhost for dev) | Web Crypto/WebRTC secure context; production CORS/origin allowlist enforces `https://` | Config validation tested; real TLS deployment not performed |
| WebSocket `/ws` reachable through edge | Same origin; Caddy proxies upgrade; no query tokens | Local Caddy+signaling `/ws` gate verified; real WSS upgrade (Day 2) unverified |
| Outbound UDP for WebRTC/STUN/TURN | Direct peer connectivity tries host/srflx; TURN relay uses UDP 3478 + relay range (v1 has no TURN over TCP/TLS) | Not yet tested with real peers; UDP-blocked networks expected to fail relay |
| UDP 443 (HTTP/3) optional | Caddy publishes 443/udp; browsers fall back to HTTP/2 over TCP if blocked | Not explicitly tested |
| Host tools for development | Node 24.13.x + npm 11.x, Go 1.27.5, Docker (Compose v2, BuildKit), Playwright Chromium | Verified on Windows 11 + Docker Desktop; first Linux CI run passed on Ubuntu (run `53013360023`) |
| Server host | Linux VM with Docker Engine + Compose v2, public IPv4, ports 80/443 TCP, 3478 UDP, relay UDP range; host networking for coturn | Compose model validated; real Linux VM not yet deployed |

No Internet Explorer, legacy EdgeHTML, text-only browsers, or environments without Web Crypto/WebRTC are supported.
Mobile is not claimed supported; layout is responsive but touch flows, background-tab throttling, storage quotas,
and mobile browser WebRTC behavior are untested.

## 4. Build and toolchain compatibility

| Component | Pinned version / constraint | Notes |
| --- | --- | --- |
| Node.js | `>=24.13.0 <25` (`apps/web/.nvmrc`: `24.13.1`) | Verified with Node v24.13.1 / npm 11.8.0 on Windows |
| TypeScript | 5.9.3, strict project references (`tsc -b`) | `npm run typecheck` |
| Vite / plugin-react | 8.4.6 / 6.4.0 | Requires modern Node; build output in `apps/web/dist` |
| React | 19.3.1 (`react-dom` 19.3.1) | Shell only |
| Tailwind CSS | 4.3.5 via `@tailwindcss/vite` | CSS-first token config in `src/index.css` |
| Vitest / jsdom | 5.1.2 / 29.0.0 | jsdom does not implement real WebRTC/Web Crypto; detector is tested via injected environment |
| Playwright | 1.66.1, Chromium only | Install browsers with `cd apps/web && npx playwright install chromium` |
| Go | 1.27.5 (module `go 1.27.5`) | Verified on windows/amd64 and Linux containers; stdlib only |
| Docker images | Pinned digests in Dockerfiles/Compose/CI | `linux/amd64` and `linux/arm64` multi-arch digests pinned; only amd64 exercised locally on this host |
| Generated artifacts | `apps/web/dist`, `dist-signaling-server` on `make build` | Not committed |

Windows notes: `make` and `sh` are not built in; use Git Bash (verified with GNU bash 5.3.15) to run `scripts/*.sh`
directly. Paths and line endings are protected by `.gitattributes`/`.editorconfig`. Console code-page 437 can
mis-render UTF-8 punctuation in terminal output; files are UTF-8.

## 5. Version support policy

- **Protocol v1** is strict; browser support does not change wire compatibility. Any protocol change requires a
  version bump (see [VERSIONING.md](protocols/VERSIONING.md)).
- **App/browser matrix:** a browser is listed as supported only after the full transfer E2E passes in that browser
  (two isolated contexts, byte-identical output, safety-code confirmation, cancel/error paths) and is recorded here
  with date, version, OS, and commit SHA.
- **Minimum browser versions** will be set when Firefox/WebKit validation is completed; until then, the product
  says "Chromium-tested foundation shell; transfer browser support unverified."
- **Server runtime:** production images pin base digests and Go/Node versions; Dependabot tracks updates, and
  rebuilds are required for base-image security patches.

## 6. Known compatibility gaps to close

1. No real transfer exists yet to test on any browser (Days 2–4).
2. Firefox, WebKit/Safari, Edge, and mobile browsers are completely untested for shell and future runtime.
3. Capability detector does not yet check every Web Crypto method the handshake will call (sign/verify/generateKey/
   deriveKey/import/export) or RTCDataChannel binaryType support behavior.
4. No RTCDataChannel/backpressure or File System Access/OPFS behavioral tests.
5. TURN relay path and UDP-blocked/firewalled network behavior are untested; coturn has no TURN/TLS/TCP fallback.
6. No automated responsive, 200% zoom, touch, or screen-reader testing.
7. Production images built locally only on `linux/amd64`; arm64 builds not exercised.
