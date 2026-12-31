import { useCallback, useEffect, useState } from 'react';

export type ServiceHealth = 'checking' | 'online' | 'offline';

const HEALTH_ENDPOINT = '/healthz';

interface HealthPayload {
  readonly status?: unknown;
  readonly service?: unknown;
}

async function probeSignaling(signal: AbortSignal): Promise<boolean> {
  try {
    const response = await fetch(HEALTH_ENDPOINT, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      cache: 'no-store',
      credentials: 'omit',
      signal,
    });
    if (!response.ok) {
      return false;
    }
    const payload: unknown = await response.json();
    if (typeof payload !== 'object' || payload === null) {
      return false;
    }
    const candidate = payload as HealthPayload;
    return candidate.status === 'ok' && candidate.service === 'peerdrop-signaling';
  } catch {
    return false;
  }
}

export interface ServiceHealthState {
  readonly status: ServiceHealth;
  readonly retry: () => void;
}

export function useServiceHealth(): ServiceHealthState {
  const [status, setStatus] = useState<ServiceHealth>('checking');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    void probeSignaling(controller.signal).then((healthy) => {
      if (!controller.signal.aborted) {
        setStatus(healthy ? 'online' : 'offline');
      }
    });
    return () => {
      controller.abort();
    };
  }, [attempt]);

  const retry = useCallback(() => {
    setStatus('checking');
    setAttempt((current) => current + 1);
  }, []);

  return { status, retry };
}
