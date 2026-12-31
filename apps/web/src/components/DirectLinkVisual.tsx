import { Laptop, LockKeyhole, MonitorSmartphone } from 'lucide-react';

function DeviceNode({
  icon,
  role,
  detail,
  tag,
}: {
  readonly icon: React.ReactNode;
  readonly role: string;
  readonly detail: string;
  readonly tag: string;
}) {
  return (
    <div className="flex items-center gap-4 rounded-2xl border border-white/8 bg-ink-950/55 p-4">
      <div className="flex size-11 shrink-0 items-center justify-center rounded-xl border border-white/10 bg-white/[0.045] text-mist-100">
        {icon}
      </div>
      <div className="min-w-0">
        <p className="text-sm font-semibold text-mist-50">{role}</p>
        <p className="mt-0.5 truncate font-mono text-[0.66rem] tracking-wide text-mist-400">
          {detail}
        </p>
      </div>
      <span className="ml-auto shrink-0 rounded-full border border-white/10 px-2 py-1 font-mono text-[0.6rem] tracking-[0.12em] text-mist-400 uppercase">
        {tag}
      </span>
    </div>
  );
}

export function DirectLinkVisual() {
  return (
    <aside className="relative mx-auto w-full max-w-md" aria-label="PeerDrop protocol blueprint">
      <div className="visual-aura" aria-hidden="true" />

      <div className="glass-panel relative overflow-hidden p-5 sm:p-6">
        <div className="flex items-center justify-between gap-4">
          <p className="font-mono text-[0.64rem] tracking-[0.2em] text-mist-400 uppercase">
            Protocol blueprint · v1
          </p>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-pd-cyan/20 bg-pd-cyan/[0.07] px-2.5 py-1 font-mono text-[0.6rem] tracking-[0.14em] text-pd-cyan uppercase">
            <LockKeyhole className="size-3" aria-hidden="true" />
            E2EE
          </span>
        </div>

        <div className="mt-5">
          <DeviceNode
            icon={<Laptop className="size-5" aria-hidden="true" />}
            role="Sender browser"
            detail="seals chunks locally"
            tag="Origin A"
          />
        </div>

        <div className="link-rail" aria-hidden="true">
          <span className="packet packet-forward packet-one" />
          <span className="packet packet-forward packet-two" />
          <span className="packet packet-ack packet-one" />
          <div className="rail-badge">
            <LockKeyhole className="size-4" />
          </div>
        </div>

        <div className="sr-only">
          The sender seals file chunks in the browser and sends them directly to the recipient over
          an encrypted WebRTC DataChannel. Acknowledgements travel back in the opposite direction.
        </div>

        <div className="flex items-center justify-center gap-2 font-mono text-[0.62rem] tracking-[0.16em] text-mist-400 uppercase">
          Sealed · ordered · backpressured
        </div>

        <div className="mt-5">
          <DeviceNode
            icon={<MonitorSmartphone className="size-5" aria-hidden="true" />}
            role="Recipient browser"
            detail="verifies, then saves"
            tag="Origin B"
          />
        </div>

        <div className="mt-5 grid grid-cols-2 gap-2 border-t border-white/8 pt-5">
          {[
            ['Key agreement', 'ECDH P-256'],
            ['Key derivation', 'HKDF-SHA-256'],
            ['Payload cipher', 'AES-256-GCM'],
            ['Handshake proof', 'HMAC-SHA-256'],
          ].map(([label, value]) => (
            <div
              key={label}
              className="rounded-xl border border-white/8 bg-white/[0.025] px-3 py-2.5"
            >
              <p className="font-mono text-[0.58rem] tracking-[0.12em] text-mist-400 uppercase">
                {label}
              </p>
              <p className="mt-1 font-mono text-[0.7rem] text-mist-100">{value}</p>
            </div>
          ))}
        </div>
      </div>

      <p className="mt-4 text-center font-mono text-[0.6rem] tracking-[0.14em] text-mist-400 uppercase">
        Architectural illustration — not an active session
      </p>
    </aside>
  );
}
