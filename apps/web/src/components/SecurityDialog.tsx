import * as Dialog from '@radix-ui/react-dialog';
import { KeyRound, Server, ShieldAlert, X } from 'lucide-react';

function BoundaryRow({
  icon,
  title,
  children,
}: {
  readonly icon: React.ReactNode;
  readonly title: string;
  readonly children: React.ReactNode;
}) {
  return (
    <div className="flex gap-4">
      <div className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-xl border border-white/10 bg-white/[0.04] text-pd-cyan">
        {icon}
      </div>
      <div>
        <h3 className="text-sm font-semibold text-mist-50">{title}</h3>
        <p className="mt-1.5 text-sm leading-6 text-mist-300">{children}</p>
      </div>
    </div>
  );
}

export function SecurityDialog() {
  return (
    <Dialog.Root>
      <Dialog.Trigger asChild>
        <button type="button" className="btn-quiet px-3.5 py-2 text-xs">
          Security model
        </button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="dialog-overlay" />
        <Dialog.Content className="dialog-content">
          <div className="flex items-start justify-between gap-6">
            <div>
              <p className="eyebrow">Trust boundary</p>
              <Dialog.Title className="mt-3 text-2xl font-semibold tracking-[-0.04em] text-mist-50 sm:text-3xl">
                The trust model, plainly stated.
              </Dialog.Title>
            </div>
            <Dialog.Close asChild>
              <button
                type="button"
                className="inline-flex size-9 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.04] text-mist-300 transition-colors hover:bg-white/10 hover:text-mist-50"
                aria-label="Close security model"
              >
                <X className="size-4" aria-hidden="true" />
              </button>
            </Dialog.Close>
          </div>

          <Dialog.Description className="mt-4 text-sm leading-7 text-mist-300">
            PeerDrop separates the control plane from the data plane so the signaling service never
            needs your files or your pairing secret. End-to-end encryption is a protocol property —
            not a promise that the web itself is trusted.
          </Dialog.Description>

          <div className="mt-7 space-y-6">
            <BoundaryRow
              icon={<Server className="size-4" aria-hidden="true" />}
              title="What the server can see"
            >
              The transfer identifier, WebSocket liveness, SDP and ICE signaling, source IP and
              connection timestamps. In deployment, TURN relays may also observe network metadata.
              The server never receives file bytes, file names or sizes, derived keys, or the
              pairing secret.
            </BoundaryRow>

            <BoundaryRow
              icon={<KeyRound className="size-4" aria-hidden="true" />}
              title="What stays between browsers"
            >
              The 256-bit pairing secret from the link fragment, ephemeral ECDH private keys,
              derived directional AES-256-GCM keys, handshake proofs, transfer manifests, chunk
              plaintext and whole-file verification results. The fragment is removed from history
              immediately and never persisted.
            </BoundaryRow>

            <BoundaryRow
              icon={<ShieldAlert className="size-4" aria-hidden="true" />}
              title="The caveat that matters"
            >
              The PeerDrop origin serves the JavaScript that executes in both browsers. A
              compromised origin, dependency or build pipeline could read client secrets or alter
              encryption before it runs. End-to-end encryption does not protect against a malicious
              application origin. WebRTC can also reveal IP addresses to a peer or relay — PeerDrop
              does not promise anonymity.
            </BoundaryRow>
          </div>

          <div className="mt-8 rounded-2xl border border-pd-cyan/15 bg-pd-cyan/[0.045] p-4 text-sm leading-6 text-mist-300">
            This foundation build documents the complete protocol. Pairing, encryption handshake and
            file transfer are implemented in subsequent milestones and are not active here.
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
