# PeerDrop — UI Design System

- **Status:** The Day 1 landing shell implements the visual foundation and accessibility baseline described here.
  Transfer, pairing, and dialog flows beyond the security-model dialog are design targets; the current build has no
  fake buttons for them.
- **Source of truth for tokens and classes:** [`apps/web/src/index.css`](../apps/web/src/index.css) and the
  components under [`apps/web/src/components`](../apps/web/src/components). This document explains intent and
  usage rules; if they diverge, the code and this document must be reconciled in the same change.
- **Related:** [PRD](PRD.md) · [SYSTEM_ARCHITECTURE.md](SYSTEM_ARCHITECTURE.md) · [PRIVACY.md](PRIVACY.md) ·
  [ADR 0006](adr/0006-browser-storage-and-secrets.md)

## 1. Design direction

**Calm technical confidence.** PeerDrop handles private files, so the interface should feel like a trustworthy
utility rather than a growth-driven web app:

- Dark, low-glare surface suitable for long sessions; restrained cyan/blue/violet accents used for focus, status,
  and the "signal in transit" motif — never for fake activity or fake success.
- Typography pairs **Manrope Variable** (friendly, highly legible UI/headings) with **JetBrains Mono Variable**
  (eyebrows, protocol labels, status metadata, future safety codes). Both fonts are self-hosted via
  `@fontsource-variable/*`; no third-party font requests.
- Honesty is a visual principle: the "Foundation preview" notice, real service health badge, capability
  report, and explicit trust caveats are first-class content, not buried footnotes.
- Motion is decorative and minimal; every animation is disabled or reduced under `prefers-reduced-motion: reduce`.

There are no screenshots committed to the repository as of Day 1; the running app is the reference
(`cd apps/web && npm run dev`).

## 2. Design tokens

Defined in the Tailwind v4 `@theme` block (`src/index.css`):

| Token | Value | Role |
| --- | --- | --- |
| `--color-ink-950` | `#05070d` | Page background, deepest surface |
| `--color-ink-900` | `#080c17` | Section band background |
| `--color-ink-850` | `#0b1120` | Elevated inset surface |
| `--color-ink-800` | `#101829` | Dialog fallback / focusable skip link |
| `--color-ink-700` | `#1a2540` | Subtle borders/elevated edges (sparingly) |
| `--color-mist-50` | `#f7f9ff` | Primary headings, strongest text |
| `--color-mist-100` | `#e9effc` | Emphasized body/labels |
| `--color-mist-200` | `#cbd6ee` | Default body text (on ink) |
| `--color-mist-300` | `#a9b8d6` | Secondary body copy |
| `--color-mist-400` | `#8292b3` | Muted metadata, eyebrows, decorative labels |
| `--color-pd-blue` | `#4c8dff` | Brand blue, ambient glows |
| `--color-pd-cyan` | `#4ee6f5` | Primary accent: focus ring, status dots, highlights |
| `--color-pd-violet` | `#8b6cff` | Secondary gradient accent |
| `--color-pd-green` | `#5fe3ab` | Positive/available/online status |
| `--color-pd-amber` | `#f7c36a` | Caution, optional/limits, missing capability |
| `--color-pd-red` | `#ff8394` | Error/destructive (reserved for future error states) |
| `--shadow-glass` | `0 32px 90px rgb(0 0 0 / 0.42), inset 0 1px 0 rgb(255 255 255 / 0.06)` | Glass panel elevation |

Supporting conventions: body background uses three low-opacity radial gradients (blue, violet, cyan) over
`ink-950`; a faint `grid-veil` overlay fades downward behind the hero; a `hero-glow` radial orb sits top-right. All
are `pointer-events: none` and decorative (`aria-hidden="true"` where rendered as elements).

Contrast rule: `mist-400` is for secondary metadata on dark surfaces, not long-form essential copy. When adding
new text/background pairs, verify WCAG 2.2 AA contrast (4.5:1 body, 3:1 large text/UI). Accessibility of future
components must be checked with real tooling; automated contrast audits are not yet part of CI.

## 3. Typography

| Role | Family | Size / tracking / weight | Classes |
| --- | --- | --- | --- |
| Eyebrow | JetBrains Mono | `0.66rem`, uppercase, tracking `0.2em`, medium | `.eyebrow` |
| Hero headline | Manrope | `clamp(3rem, 8vw, 5.9rem)`, line-height `0.94`, tracking `-0.06em`, semibold, balanced | utility classes in `App.tsx` |
| Section title | Manrope | `clamp(2rem, 4.6vw, 3.65rem)`, line-height `1.02`, tracking `-0.05em`, semibold, balanced | `.section-title` |
| Card/dialog title | Manrope | `text-lg`–`text-3xl` semibold, tracking `-0.035em` to `-0.04em` | component classes |
| Body | Manrope | `text-sm`–`text-lg`, line-height `1.5`–`1.75`; secondary copy `mist-300` | utility classes |
| Metadata/code | JetBrains Mono | `0.6rem`–`0.68rem`, uppercase tracking `0.08em`–`0.18em` | utility classes |
| Gradient highlight | Manrope | Same as headline; blue → cyan → violet text clip | `.text-gradient` |

Long tokens (safety codes, transfer IDs, URLs) use monospace with `break-all`/scroll containers when introduced.
Headings never use gradient for essential status; color is not the only carrier of meaning.

## 4. Layout and breakpoints

- Max content width `max-w-7xl` (80rem) with responsive horizontal padding: `px-5` (<640), `sm:px-8`, `lg:px-12`.
- Tailwind default breakpoints in use: `sm` 40rem, `md` 48rem, `lg` 64rem, `xl` 80rem.
- Hero: single column on small screens; two columns from `lg` (copy left, `DirectLinkVisual` right).
- Trust cards: one column → two (`md`) → 12-column grid (`xl`, spans 5/4/3 with full-width limits panel).
- Protocol section: two columns from `lg` (narrative left, 2-column primitive list right).
- Readiness: two columns from `lg` (`0.8fr / 1.2fr`), capability cards 1 column → 2 (`sm`).
- Header hides anchor links and health badge progressively on small screens; the security dialog trigger stays
  reachable. Minimum supported viewport width is 320px (body `min-width: 320px`).
- Spacing rhythm follows Tailwind steps (`gap-3/4/6/8/12`, section padding `py-20`–`py-32`).

Responsive behavior is implemented via CSS and exercised only at Playwright's Desktop Chrome viewport in CI so far;
real mobile/tablet and zoom checks remain a Day 4/5 manual task.

## 5. Core components (implemented)

| Component | File | Anatomy and states |
| --- | --- | --- |
| Brand mark | `components/Brand.tsx` | Inline SVG mark + optional wordmark; decorative mark has `aria-hidden` or sits beside accessible text. |
| Buttons/links | `.btn-primary`, `.btn-quiet` in `index.css` | Pill shape, min-height `2.75rem` (44px touch target), semibold `0.875rem`. Primary: blue→cyan→violet gradient, dark text, glow shadow; hover lifts 1px; active resets. Quiet: translucent surface, subtle border, `mist-100` text. Focus uses global cyan outline. |
| Navigation link | `.nav-link` | `0.82rem`, `mist-300` → `mist-50` on hover; used for in-page anchors. |
| Service health badge | `components/ServiceHealthBadge.tsx` | Driven by `useServiceHealth` (`checking` / `online` / `offline`). Shows status dot + label + optional Retry button; `aria-label` "Signaling online health check"/"Signaling unreachable health check". Never displays "online" unless `/healthz` returned 200 with expected JSON. Hidden below `lg` in header (content redundancy only; not a fake state). |
| Foundation notice | `.foundation-note` | Cyan-tinted inline banner labelled "Foundation preview"; states plainly that pairing/transfer are not enabled. Full-width, wraps, visible near the top of the page. |
| Trust card | `components/TrustCard.tsx` (`TrustCard`, `PrimitiveRow`) | Glass panel with index `01…`, icon chip, title, body, optional footnote. `PrimitiveRow` is a definition-list style pair: label / value / detail. |
| Direct-link visual | `components/DirectLinkVisual.tsx` | Decorative diagram of two browser nodes joined by an animated rail with packets and an end-to-end encrypted badge; purely visual, hidden from assistive tech where appropriate. |
| Readiness section | `components/BrowserReadinessSection.tsx` | Status pill (`role="status"`) reports `X of 5 required capabilities detected` or `N required capabilities missing`; "Re-run check" button; list `aria-label="Detected browser capabilities"` with seven `li` items, each a label, status chip (`Available`/`Missing`/`Optional`), description, and unavailable note. |
| Security dialog | `components/SecurityDialog.tsx` | Radix Dialog: trigger "Security model"; overlay blur; focus trap, Escape/overlay close, labelled close button. Content: title, description, three boundary rows (server sees / stays between browsers / caveat), and foundation notice. |
| Skip link | `.skip-link` | First focusable element; jumps to `#main-content`; slides into view on focus. |
| Footer | in `App.tsx` | Brand, docs links (Architecture, Protocol, Security, Privacy, GitHub) opening in new tab with `rel="noreferrer"`, version and MIT label. |

All visible controls in the Day 1 shell are functional (health probe + retry, anchor navigation, capability
re-check, docs links, security dialog). There are intentionally no disabled "Send" or "Join" buttons standing in
for unimplemented features.

## 6. Interaction and motion

- Global focus ring: `2px solid var(--color-pd-cyan)` with `3px` offset and `6px` radius on `:focus-visible`.
- Smooth scrolling on `html`, disabled under reduced motion.
- Animations: `soft-pulse` (status dot, 2.2s), `packet-forward`/`packet-ack` (decorative packet loop), `overlay-in`
  (180ms), `dialog-in` (200ms cubic-bezier). `prefers-reduced-motion: reduce` collapses durations to ~0 and hides
  packets.
- Hover transitions 160–180ms on colors, borders, shadows, transforms. No motion conveys essential state; reduced-
  motion users still see labels/chips.
- Dialogs must keep Radix's built-in focus management; do not replace with custom portals.

## 7. Accessibility baseline

Implemented in the shell:

- Semantic landmarks: `<header>`, `<nav aria-label="Primary">`, `<main id="main-content">`, footer nav
  (`aria-label="Documentation"`), section headings in order, single `<h1>`.
- Keyboard: skip link, visible focus, native anchors/buttons, Radix Dialog keyboard semantics (Escape closes,
  focus trapped and restored, labelled by `Dialog.Title`, described by `Dialog.Description`).
- Status announcements: health badge exposes a live status label (component sets `aria-label`); readiness summary
  uses `role="status"`; readiness list is a real `<ul>` with an accessible name.
- Decorative SVGs/icons use `aria-hidden="true"`; the brand link has `aria-label="PeerDrop home"`.
- Motion respects `prefers-reduced-motion`; color-scheme is declared `dark` and theme-color meta set.
- Content reflows at 320px; touch targets for primary/quiet buttons are at least 44px high; dialog close button is
  36px with a larger hit area via padding in future revisions if audit requires.
- External doc/GitHub links use `target="_blank" rel="noreferrer"` and descriptive text.

Not yet verified: automated axe/contrast checks, screen-reader walkthrough (NVDA/VoiceOver), 200% zoom, and
keyboard-only E2E beyond opening/closing the dialog. These are required before an accessibility conformance claim.

## 8. Truthful content rules

1. **No fake transfer UI.** Until a capability exists end-to-end, do not show enabled-looking send/join/progress
   controls. The "Foundation preview" notice must remain until pairing and transfer are real; update it rather than
   silently removing it.
2. **State names match reality.** Distinguish signaling-connected, channel-open, authenticated, consent, transfer,
   verification, and completed states. Never label "DataChannel negotiated" as "Encrypted" or "Transfer complete".
   `SIGNALING_COMPLETE` is not `READY`.
3. **Digest claim matches computation.** "Verified" may appear only after all required checks; for files > 64 MiB,
   say "every chunk authenticated and byte count verified" — never "whole-file digest verified".
4. **Direct vs relayed.** Only claim a direct transfer when ICE selected a host/srflx candidate pair; if relayed,
   say so plainly. Unknown → say unknown/checking.
5. **Resume is not promised.** Explain that refresh/close loses the pairing secret and an interrupted transfer
   restarts from the beginning.
6. **Trust caveat stays visible.** The origin-serves-the-code caveat, IP exposure, and zero-cost limitations must
   remain discoverable in the security dialog and docs; do not soften into "100% private/anonymous".
7. **Errors are safe and actionable.** Use stable error codes from the protocol mapped to plain-language guidance;
   never echo raw tokens, pairing secrets, SDP, or server internals.

## 9. Planned components (Days 2–5)

Design targets, to be built only with real behavior:

- **Create/join landing actions:** primary "Send files" creates a session; invited route parses fragment, strips
  it, and enters the receiver flow. Invite link field with copy button and expiry countdown.
- **Pairing/safety-code panel:** large monospace 16-digit grouped code (`XXXX XXXX XXXX XXXX`), explicit
  "Codes match" (primary) and "Abort" (quiet/danger) buttons, explanatory copy about comparing over a trusted
  channel, no auto-confirm.
- **Manifest consent sheet:** receiver-facing file list (sanitized names as text, human-readable sizes, count,
  total, digest-verified availability hint), Accept (primary) / Reject (quiet); rejection returns sender to a
  clear declined state.
- **Transfer workspace:** per-file progress bars with real bytes/total, current file, smoothed rate/ETA only when
  computed from measured samples, overall status chip, Cancel (destructive style), Pause/Resume only if truly
  supported by the engine (otherwise omit).
- **Completion summary:** verified byte/digest status per file, save actions, truthful relay/direct indicator.
- **Error/expired states:** distinct `EXPIRED`, `CANCELLED`, `FAILED` panels with safe code + next action.
- **Local-data control:** explain OPFS/IndexedDB staging when used and provide "Clear local transfer data."

Component rules for all future work: status conveyed by text + icon/shape (not color alone); destructive actions
visually distinct (`pd-red` accent, confirmation for cancel mid-transfer); loading/progress uses `role="progressbar"`
with `aria-valuenow/min/max` and text fallback; every dialog has a title, description, focus trap, and labelled close.

## 10. Styling conventions

- Tailwind utility classes for layout/spacing/typography; shared visual primitives (`.glass-panel`, `.btn-*`,
  `.eyebrow`, `.section-title`, `.foundation-note`, dialog classes) live in `index.css` under `@layer components`.
- CSS custom properties are defined once in `@theme`; reference via Tailwind tokens (`text-mist-300`,
  `border-pd-cyan/30`) rather than hard-coded hex values in components. The few gradient literals are intentional
  brand values.
- No CSS-in-JS runtime and no external stylesheet/CDN. Inline styles are only what Radix or dynamic
  progress/meter widths require; `style-src 'unsafe-inline'` exists in the CSP for Radix inline style attributes
  and is documented in [SECURITY.md](SECURITY.md).
- Prettier enforces formatting (`apps/web/.prettierrc.json`), ESLint enforces hooks/refresh/TS rules with zero
  warnings allowed, and TypeScript runs strict.
