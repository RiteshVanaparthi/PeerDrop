import { RefreshCw } from 'lucide-react';

import type { ServiceHealth } from '../hooks/useServiceHealth';

interface ServiceHealthBadgeProps {
  readonly status: ServiceHealth;
  readonly onRetry: () => void;
}

const COPY: Record<ServiceHealth, string> = {
  checking: 'Checking signaling',
  online: 'Signaling online',
  offline: 'Signaling unreachable',
};

const DOT_CLASS: Record<ServiceHealth, string> = {
  checking: 'bg-pd-cyan animate-soft-pulse',
  online: 'bg-pd-green',
  offline: 'bg-pd-amber',
};

export function ServiceHealthBadge({ status, onRetry }: ServiceHealthBadgeProps) {
  return (
    <div className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/[0.035] px-3 py-1.5 text-xs text-mist-300">
      <span
        className="inline-flex items-center gap-2"
        role="status"
        aria-live="polite"
        aria-label={`${COPY[status]} health check`}
      >
        <span className={`status-dot ${DOT_CLASS[status]}`} aria-hidden="true" />
        <span>{COPY[status]}</span>
      </span>
      {status === 'offline' ? (
        <button
          type="button"
          onClick={onRetry}
          className="ml-0.5 inline-flex items-center gap-1 rounded-full px-1.5 py-0.5 text-pd-cyan transition-colors hover:bg-white/5 hover:text-mist-50"
          aria-label="Retry signaling health check"
        >
          <RefreshCw className="size-3" aria-hidden="true" />
          Retry
        </button>
      ) : null}
    </div>
  );
}
