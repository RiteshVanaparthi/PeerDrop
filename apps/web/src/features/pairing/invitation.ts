/**
 * Invitation-link handling for PeerDrop.
 *
 * SECURITY INVARIANTS:
 * - The 256-bit pairing secret exists only in the URL fragment and in memory.
 * - It is never sent to the signaling server, persisted, or written to logs.
 * - Callers must strip the fragment with history.replaceState before starting any
 *   network request or rendering diagnostics.
 */

export const TRANSFER_ID_BYTES = 32;
export const PAIRING_SECRET_BYTES = 32;
export const TOKEN_LENGTH = 43; // base64url without padding for 32 bytes

const ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';
const TOKEN_PATTERN = /^[A-Za-z0-9_-]{43}$/;
const INVITATION_FRAGMENT_PATTERN = /^#\/join\/([A-Za-z0-9_-]{43})\.([A-Za-z0-9_-]{43})$/;

export interface Invitation {
  readonly transferId: string;
  readonly pairingSecret: string;
}

export function encodeBase64Url(bytes: Uint8Array): string {
  let output = '';
  for (let index = 0; index < bytes.length; index += 3) {
    const first = bytes[index] ?? 0;
    const second = bytes[index + 1];
    const third = bytes[index + 2];
    const chunk = (first << 16) | ((second ?? 0) << 8) | (third ?? 0);

    output += ALPHABET[(chunk >>> 18) & 0x3f];
    output += ALPHABET[(chunk >>> 12) & 0x3f];
    if (second !== undefined) {
      output += ALPHABET[(chunk >>> 6) & 0x3f];
    }
    if (third !== undefined) {
      output += ALPHABET[chunk & 0x3f];
    }
  }
  return output;
}

export function decodeBase64Url(token: string): Uint8Array | null {
  if (!TOKEN_PATTERN.test(token)) {
    return null;
  }
  const output = new Uint8Array(32);
  let buffer = 0;
  let bits = 0;
  let offset = 0;

  for (const character of token) {
    const value = ALPHABET.indexOf(character);
    if (value < 0) {
      return null;
    }
    buffer = (buffer << 6) | value;
    bits += 6;
    if (bits >= 8) {
      bits -= 8;
      output[offset] = (buffer >>> bits) & 0xff;
      offset += 1;
    }
  }

  // Reject non-canonical encodings whose unused trailing bits are non-zero.
  if (encodeBase64Url(output) !== token) {
    return null;
  }
  return output;
}

/** Generates a fresh 256-bit value. Throws if a cryptographically secure RNG is unavailable. */
export function generatePairingSecret(
  cryptoProvider: Pick<Crypto, 'getRandomValues'> | null = globalThis.crypto ?? null,
): Uint8Array {
  if (cryptoProvider === null || typeof cryptoProvider.getRandomValues !== 'function') {
    throw new Error('A cryptographically secure random number generator is unavailable.');
  }
  const secret = new Uint8Array(PAIRING_SECRET_BYTES);
  cryptoProvider.getRandomValues(secret);
  return secret;
}

export function buildInvitationFragment(transferId: string, pairingSecret: string): string {
  if (decodeBase64Url(transferId) === null || decodeBase64Url(pairingSecret) === null) {
    throw new Error('Invitation tokens must be canonical 256-bit base64url values.');
  }
  return `#/join/${transferId}.${pairingSecret}`;
}

/**
 * Parses only the canonical fragment shape. Query parameters are never treated as
 * invitation material because they leak through history, logs and Referer headers.
 */
export function parseInvitationFragment(hash: string): Invitation | null {
  const match = INVITATION_FRAGMENT_PATTERN.exec(hash);
  const transferId = match?.[1];
  const pairingSecret = match?.[2];
  if (transferId === undefined || pairingSecret === undefined) {
    return null;
  }
  if (decodeBase64Url(transferId) === null || decodeBase64Url(pairingSecret) === null) {
    return null;
  }
  return { transferId, pairingSecret };
}

export interface FragmentLocation {
  readonly pathname: string;
  readonly search: string;
}

/** Removes the fragment from the visible URL and current history entry without navigation. */
export function stripFragmentFromHistory(
  history: Pick<History, 'replaceState'>,
  location: FragmentLocation,
): void {
  history.replaceState(null, '', `${location.pathname}${location.search}`);
}

/** Best-effort in-memory erasure for byte buffers. JavaScript strings cannot be zeroized. */
export function wipeBytes(bytes: Uint8Array): void {
  bytes.fill(0);
}
