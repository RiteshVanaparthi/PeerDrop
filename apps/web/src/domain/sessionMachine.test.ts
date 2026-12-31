import { describe, expect, it } from 'vitest';
import {
  SESSION_STATES,
  SESSION_TRANSITIONS,
  TERMINAL_STATES,
  canTransition,
  isTerminalState,
  transitionSession,
} from './sessionMachine';

const EXPECTED_TRANSITIONS = {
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
} as const;

describe('session state machine', () => {
  it('defines every transition in the documented matrix', () => {
    expect(SESSION_STATES).toHaveLength(12);
    expect(SESSION_TRANSITIONS).toEqual(EXPECTED_TRANSITIONS);
  });

  it('accepts every permitted transition', () => {
    for (const from of SESSION_STATES) {
      for (const to of SESSION_TRANSITIONS[from]) {
        expect(transitionSession(from, to)).toEqual({ ok: true, from, to });
      }
    }
  });

  it('rejects every undocumented pair, including self-transitions and terminal exits', () => {
    for (const from of SESSION_STATES) {
      for (const to of SESSION_STATES) {
        if (SESSION_TRANSITIONS[from].includes(to)) {
          continue;
        }
        const result = transitionSession(from, to);
        expect(result.ok).toBe(false);
        if (!result.ok) {
          expect(result.reason).toBe(
            isTerminalState(from) ? 'TERMINAL_STATE' : 'INVALID_TRANSITION',
          );
        }
      }
    }
  });

  it('marks exactly COMPLETED, CANCELLED, EXPIRED and FAILED as terminal', () => {
    expect([...TERMINAL_STATES].sort()).toEqual(
      ['CANCELLED', 'COMPLETED', 'EXPIRED', 'FAILED'].sort(),
    );
    for (const terminal of TERMINAL_STATES) {
      expect(SESSION_TRANSITIONS[terminal]).toEqual([]);
    }
  });

  it('allows the happy path and rejects skipping authentication', () => {
    expect(canTransition('CREATED', 'WAITING_FOR_RECIPIENT')).toBe(true);
    expect(canTransition('WAITING_FOR_RECIPIENT', 'RECIPIENT_CONNECTED')).toBe(true);
    expect(canTransition('RECIPIENT_CONNECTED', 'AUTHENTICATING')).toBe(true);
    expect(canTransition('AUTHENTICATING', 'READY')).toBe(true);
    expect(canTransition('READY', 'TRANSFERRING')).toBe(true);
    expect(canTransition('TRANSFERRING', 'COMPLETED')).toBe(true);

    expect(canTransition('RECIPIENT_CONNECTED', 'READY')).toBe(false);
    expect(canTransition('AUTHENTICATING', 'TRANSFERRING')).toBe(false);
    expect(canTransition('COMPLETED', 'TRANSFERRING')).toBe(false);
  });

  it('requires recovery to pass through RECONNECTING', () => {
    expect(canTransition('TRANSFERRING', 'RECONNECTING')).toBe(true);
    expect(canTransition('RECONNECTING', 'PAUSED')).toBe(true);
    expect(canTransition('TRANSFERRING', 'READY')).toBe(false);
    expect(canTransition('PAUSED', 'COMPLETED')).toBe(false);
  });
});
