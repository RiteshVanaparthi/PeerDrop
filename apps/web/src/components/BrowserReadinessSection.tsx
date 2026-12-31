import { Check, CircleAlert, Minus, RefreshCw } from 'lucide-react';

import type { BrowserReadiness } from '../lib/browserCapabilities';

interface BrowserReadinessSectionProps {
  readonly readiness: BrowserReadiness;
  readonly onRecheck: () => void;
}

export function BrowserReadinessSection({ readiness, onRecheck }: BrowserReadinessSectionProps) {
  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] lg:gap-14">
      <div>
        <p className="eyebrow">Browser readiness</p>
        <h2 id="readiness-title" className="section-title mt-4">
          Check the browser you are holding.
        </h2>
        <p className="mt-5 max-w-md text-base leading-7 text-mist-300">
          PeerDrop relies on browser-native networking and cryptography — nothing is installed and
          no extension is needed. This check runs entirely on this device.
        </p>

        <div
          className={`mt-7 inline-flex items-center gap-3 rounded-full border px-4 py-2 text-sm font-semibold ${
            readiness.ready
              ? 'border-pd-green/30 bg-pd-green/10 text-pd-green'
              : 'border-pd-amber/30 bg-pd-amber/10 text-pd-amber'
          }`}
          role="status"
        >
          {readiness.ready ? (
            <Check className="size-4" aria-hidden="true" />
          ) : (
            <CircleAlert className="size-4" aria-hidden="true" />
          )}
          {readiness.ready
            ? `${readiness.requiredAvailable} of ${readiness.requiredTotal} required capabilities detected`
            : `${readiness.requiredTotal - readiness.requiredAvailable} required capabilities missing`}
        </div>

        <div className="mt-6">
          <button type="button" className="btn-quiet" onClick={onRecheck}>
            <RefreshCw className="size-4" aria-hidden="true" />
            Re-run check
          </button>
        </div>
      </div>

      <ul className="grid gap-3 sm:grid-cols-2" aria-label="Detected browser capabilities">
        {readiness.capabilities.map((capability) => (
          <li
            key={capability.id}
            className={`rounded-2xl border p-4 ${
              capability.available
                ? 'border-white/8 bg-white/[0.035]'
                : 'border-pd-amber/20 bg-pd-amber/[0.045]'
            }`}
          >
            <div className="flex items-start justify-between gap-3">
              <p className="text-sm font-semibold text-mist-100">{capability.label}</p>
              <span
                className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-1 font-mono text-[0.65rem] tracking-wide uppercase ${
                  capability.available
                    ? 'bg-pd-green/10 text-pd-green'
                    : capability.required
                      ? 'bg-pd-amber/10 text-pd-amber'
                      : 'bg-white/5 text-mist-400'
                }`}
              >
                {capability.available ? (
                  <Check className="size-3" aria-hidden="true" />
                ) : (
                  <Minus className="size-3" aria-hidden="true" />
                )}
                {capability.available ? 'Available' : capability.required ? 'Missing' : 'Optional'}
              </span>
            </div>
            <p className="mt-2 text-sm leading-6 text-mist-400">{capability.description}</p>
            {!capability.available ? (
              <p className="mt-2 text-xs leading-5 text-mist-300">{capability.unavailableNote}</p>
            ) : null}
          </li>
        ))}
      </ul>
    </div>
  );
}
