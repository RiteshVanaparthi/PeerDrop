import { ArrowRight, KeyRound, ServerOff, ShieldCheck } from 'lucide-react';
import { useState } from 'react';

import { BrandMark } from '../components/Brand';
import { BrowserReadinessSection } from '../components/BrowserReadinessSection';
import { DirectLinkVisual } from '../components/DirectLinkVisual';
import { SecurityDialog } from '../components/SecurityDialog';
import { ServiceHealthBadge } from '../components/ServiceHealthBadge';
import { PrimitiveRow, TrustCard } from '../components/TrustCard';
import { useServiceHealth } from '../hooks/useServiceHealth';
import {
  inspectBrowserCapabilities,
  readBrowserEnvironment,
  type BrowserReadiness,
} from '../lib/browserCapabilities';

const PROTOCOL_URL = 'https://github.com/RiteshVanaparthi/PeerDrop/blob/main/docs/PROTOCOL_SPEC.md';
const REPOSITORY_URL = 'https://github.com/RiteshVanaparthi/PeerDrop';

function DocLink({ path, children }: { readonly path: string; readonly children: string }) {
  const href = path.startsWith('https://') ? path : `${REPOSITORY_URL}/blob/main/docs/${path}`;
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="transition-colors hover:text-mist-50"
    >
      {children}
    </a>
  );
}

export function App() {
  const health = useServiceHealth();
  const [readiness, setReadiness] = useState<BrowserReadiness>(() =>
    inspectBrowserCapabilities(readBrowserEnvironment()),
  );

  return (
    <div id="top" className="relative min-h-screen overflow-hidden">
      <div className="grid-veil" aria-hidden="true" />
      <div className="hero-glow" aria-hidden="true" />

      <a href="#main-content" className="skip-link">
        Skip to content
      </a>

      <header className="relative z-20 mx-auto flex w-full max-w-7xl items-center gap-4 px-5 py-6 sm:px-8 lg:px-12">
        <a href="#top" className="flex shrink-0 items-center gap-3" aria-label="PeerDrop home">
          <BrandMark />
          <span className="text-[1.05rem] font-bold tracking-[-0.03em] text-mist-50">PeerDrop</span>
          <span className="hidden rounded-full border border-white/10 bg-white/[0.035] px-2 py-0.5 font-mono text-[0.6rem] tracking-[0.18em] text-mist-400 uppercase sm:inline">
            v0.1
          </span>
        </a>

        <div className="ml-auto flex items-center gap-3">
          <div className="hidden lg:block">
            <ServiceHealthBadge status={health.status} onRetry={health.retry} />
          </div>
          <nav className="flex items-center gap-5" aria-label="Primary">
            <a href="#trust" className="nav-link hidden md:inline-flex">
              Trust
            </a>
            <a href="#protocol" className="nav-link hidden md:inline-flex">
              Protocol
            </a>
            <a href="#readiness" className="nav-link hidden sm:inline-flex">
              Readiness
            </a>
            <SecurityDialog />
          </nav>
        </div>
      </header>

      <main id="main-content" className="relative z-10">
        <section className="mx-auto grid w-full max-w-7xl gap-14 px-5 pt-10 pb-20 sm:px-8 sm:pt-16 lg:grid-cols-[minmax(0,1.12fr)_minmax(0,0.88fr)] lg:items-center lg:gap-12 lg:px-12 lg:pt-20 lg:pb-28">
          <div>
            <p className="eyebrow inline-flex items-center gap-2">
              <span className="status-dot bg-pd-cyan animate-soft-pulse" aria-hidden="true" />
              Private connections. Direct transfers.
            </p>

            <h1 className="mt-6 max-w-3xl text-[clamp(3rem,8vw,5.9rem)] leading-[0.94] font-semibold tracking-[-0.06em] text-balance text-mist-50">
              Send files <span className="text-gradient">device to device.</span>{' '}
              <span className="text-mist-400">Nothing stays in the middle.</span>
            </h1>

            <p className="mt-7 max-w-xl text-base leading-7 text-mist-300 sm:text-lg sm:leading-8">
              PeerDrop moves your files through an encrypted browser-to-browser link. Our server
              coordinates the handshake — it never receives the contents of your files.
            </p>

            <div className="mt-9 flex flex-wrap items-center gap-3">
              <a href="#readiness" className="btn-primary">
                Check browser readiness
                <ArrowRight className="size-4" aria-hidden="true" />
              </a>
              <a href={PROTOCOL_URL} target="_blank" rel="noreferrer" className="btn-quiet">
                Read the protocol spec
              </a>
            </div>

            <div className="mt-7 flex flex-wrap gap-x-5 gap-y-2 font-mono text-[0.68rem] tracking-[0.08em] text-mist-400 uppercase">
              <span>No account wall</span>
              <span aria-hidden="true">/</span>
              <span>No file storage</span>
              <span aria-hidden="true">/</span>
              <span>No analytics</span>
            </div>
          </div>

          <DirectLinkVisual />
        </section>

        <div className="mx-auto w-full max-w-7xl px-5 sm:px-8 lg:px-12">
          <div className="foundation-note">
            <span className="shrink-0 font-mono text-[0.65rem] tracking-[0.18em] text-pd-cyan uppercase">
              Foundation preview
            </span>
            <p className="text-sm leading-6 text-mist-300">
              Day 1 establishes the interface, security architecture and service foundation. Pairing
              and live transfer sessions are not enabled in this build yet — nothing here pretends
              otherwise.
            </p>
          </div>
        </div>

        <section
          id="trust"
          className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 lg:px-12 lg:py-32"
        >
          <div className="max-w-3xl">
            <p className="eyebrow">Trust architecture</p>
            <h2 className="section-title mt-4">Privacy is an architecture, not a setting.</h2>
            <p className="mt-5 max-w-2xl text-base leading-7 text-mist-300 sm:text-lg sm:leading-8">
              PeerDrop is designed around a small control plane and a direct data plane. Here is
              exactly where each responsibility lives.
            </p>
          </div>

          <div className="mt-12 grid gap-4 md:grid-cols-2 xl:grid-cols-12">
            <TrustCard
              className="xl:col-span-5"
              icon={<ServerOff className="size-5" aria-hidden="true" />}
              index="01"
              title="Server-blind payloads"
              body="The Go signaling service brokers session setup, SDP and ICE. File bytes travel over a WebRTC DataChannel, sealed in the browser with AES-256-GCM before they leave the device."
              footnote="If a direct path is blocked, a TURN relay forwards ciphertext — it still cannot read it."
            />
            <TrustCard
              className="xl:col-span-4"
              icon={<KeyRound className="size-5" aria-hidden="true" />}
              index="02"
              title="A secret that stays in memory"
              body="A 256-bit pairing secret lives in the link fragment. The browser parses it, removes it from history with replaceState, and never sends it to the signaling server or writes it to storage."
              footnote="Refresh or close the tab and the in-memory secret is gone."
            />
            <TrustCard
              className="xl:col-span-3"
              icon={<ShieldCheck className="size-5" aria-hidden="true" />}
              index="03"
              title="Consent before payload"
              body="The recipient reviews the encrypted manifest and explicitly accepts before the first file chunk is scheduled."
              footnote="A rejected offer sends no file data."
            />

            <div className="glass-panel md:col-span-2 xl:col-span-12">
              <div className="grid gap-8 p-6 sm:p-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] lg:items-center">
                <div>
                  <p className="eyebrow text-pd-amber">Honest limits</p>
                  <h3 className="mt-3 text-2xl font-semibold tracking-[-0.035em] text-mist-50">
                    We do not pretend the origin is powerless.
                  </h3>
                </div>
                <p className="text-sm leading-7 text-mist-300">
                  The application origin serves the JavaScript that runs in both browsers. A
                  compromised origin or build pipeline could undermine client-side encryption and
                  read secrets. PeerDrop documents that risk plainly. WebRTC networking can also
                  expose IP addresses to a peer or relay, and the zero-cost tier is constrained —
                  never an uptime guarantee.
                </p>
              </div>
            </div>
          </div>
        </section>

        <section id="protocol" className="relative border-y border-white/8 bg-ink-900/55">
          <div className="mx-auto grid w-full max-w-7xl gap-10 px-5 py-20 sm:px-8 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:items-center lg:px-12 lg:py-24">
            <div>
              <p className="eyebrow">Protocol blueprint · v1</p>
              <h2 className="section-title mt-4">Boring primitives. Deliberate composition.</h2>
              <p className="mt-5 max-w-lg text-base leading-7 text-mist-300">
                No invented cipher and no custom transport. PeerDrop composes browser-native WebRTC
                and Web Crypto primitives under an explicit, versioned protocol.
              </p>
            </div>
            <dl className="grid gap-3 sm:grid-cols-2">
              <PrimitiveRow
                label="Peer transport"
                value="WebRTC DataChannel"
                detail="Ordered, reliable"
              />
              <PrimitiveRow
                label="Key agreement"
                value="ECDH · P-256"
                detail="Ephemeral, per session"
              />
              <PrimitiveRow label="Key derivation" value="HKDF-SHA-256" detail="Directional keys" />
              <PrimitiveRow
                label="Payload sealing"
                value="AES-256-GCM"
                detail="Header bound as AAD"
              />
              <PrimitiveRow
                label="Handshake proof"
                value="HMAC-SHA-256"
                detail="Pairing-secret bound"
              />
              <PrimitiveRow
                label="Connectivity"
                value="STUN + coturn"
                detail="Relay only when needed"
              />
            </dl>
          </div>
        </section>

        <section
          id="readiness"
          aria-labelledby="readiness-title"
          className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 lg:px-12 lg:py-32"
        >
          <BrowserReadinessSection
            readiness={readiness}
            onRecheck={() => {
              setReadiness(inspectBrowserCapabilities(readBrowserEnvironment()));
            }}
          />
        </section>
      </main>

      <footer className="relative z-10 border-t border-white/8">
        <div className="mx-auto flex w-full max-w-7xl flex-col gap-6 px-5 py-8 sm:px-8 lg:flex-row lg:items-center lg:justify-between lg:px-12">
          <div className="flex items-center gap-3">
            <BrandMark className="size-7" />
            <div>
              <p className="text-sm font-semibold text-mist-100">PeerDrop</p>
              <p className="text-xs text-mist-400">Private connections. Direct transfers.</p>
            </div>
          </div>

          <nav
            aria-label="Documentation"
            className="flex flex-wrap gap-x-5 gap-y-2 text-sm text-mist-300"
          >
            <DocLink path="SYSTEM_ARCHITECTURE.md">Architecture</DocLink>
            <DocLink path="PROTOCOL_SPEC.md">Protocol</DocLink>
            <DocLink path="SECURITY.md">Security</DocLink>
            <DocLink path="PRIVACY.md">Privacy</DocLink>
            <DocLink path={REPOSITORY_URL}>GitHub</DocLink>
          </nav>

          <p className="font-mono text-[0.65rem] tracking-[0.12em] text-mist-400 uppercase">
            Foundation preview · MIT
          </p>
        </div>
      </footer>
    </div>
  );
}
