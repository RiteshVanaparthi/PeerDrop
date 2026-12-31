/**
 * Canonical session state machine. See docs/architecture/SESSION_STATE_MACHINE.md.
 * This table is the single source of truth for legal local session transitions.
 */
export const SESSION_STATES = [
  'CREATED',
  'WAITING_FOR_RECIPIENT',
  'RECIPIENT_CONNECTED',
  'AUTHENTICATING',
  'READY',
  'TRANSFERRING',
  'PAUSED',
  'RECONNECTING',
  'COMPLETED',
  'CANCELLED',
  'EXPIRED',
  'FAILED',
] as const;

export type SessionState = (typeof SESSION_STATES)[number];

export const TERMINAL_STATES: ReadonlySet<SessionState> = new Set([
  'COMPLETED',
  'CANCELLED',
  'EXPIRED',
  'FAILED',
]);

export const SESSION_TRANSITIONS: Readonly<Record<SessionState, readonly SessionState[]>> = {
  CREATED: ['WAITING_FOR_RECIPIENT', 'CANCELLED', 'FAILED'],
  WAITING_FOR_RECIPIENT: ['RECIPIENT_CONNECTED', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  RECIPIENT_CONNECTED: ['AUTHENTICATING', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  AUTHENTICATING: ['READY', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  READY: ['TRANSFERRING', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  TRANSFERRING: ['PAUSED', 'COMPLETED', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  PAUSED: ['TRANSFERRING', 'RECONNECTING', 'CANCELLED', 'EXPIRED', 'FAILED'],
  RECONNECTING: [
    'WAITING_FOR_RECIPIENT',
    'RECIPIENT_CONNECTED',
    'READY',
    'TRANSFERRING',
    'PAUSED',
    'CANCELLED',
    'EXPIRED',
    'FAILED',
  ],
  COMPLETED: [],
  CANCELLED: [],
  EXPIRED: [],
  FAILED: [],
};

export type TransitionResult =
  | { readonly ok: true; readonly from: SessionState; readonly to: SessionState }
  | {
      readonly ok: false;
      readonly from: SessionState;
      readonly to: SessionState;
      readonly reason: 'INVALID_TRANSITION' | 'TERMINAL_STATE';
    };

export function isTerminalState(state: SessionState): boolean {
  return TERMINAL_STATES.has(state);
}

export function canTransition(from: SessionState, to: SessionState): boolean {
  return SESSION_TRANSITIONS[from].includes(to);
}

export function transitionSession(from: SessionState, to: SessionState): TransitionResult {
  if (isTerminalState(from)) {
    return { ok: false, from, to, reason: 'TERMINAL_STATE' };
  }
  if (!canTransition(from, to)) {
    return { ok: false, from, to, reason: 'INVALID_TRANSITION' };
  }
  return { ok: true, from, to };
}

export function assertTransition(from: SessionState, to: SessionState): SessionState {
  const result = transitionSession(from, to);
  if (!result.ok) {
    throw new Error(`Illegal session transition ${from} -> ${to} (${result.reason})`);
  }
  return to;
}
