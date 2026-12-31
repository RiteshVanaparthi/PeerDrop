import { describe, expect, it, vi } from 'vitest';
import {
  buildInvitationFragment,
  decodeBase64Url,
  encodeBase64Url,
  generatePairingSecret,
  parseInvitationFragment,
  stripFragmentFromHistory,
  wipeBytes,
} from './invitation';

const TRANSFER_ID = encodeBase64Url(new Uint8Array(32).fill(0x11));
const PAIRING_SECRET = encodeBase64Url(new Uint8Array(32).fill(0x22));

describe('base64url helpers', () => {
  it('encodes random 32-byte values as canonical 43-character tokens', () => {
    const bytes = new Uint8Array(32).fill(0xff);
    const encoded = encodeBase64Url(bytes);

    expect(encoded).toHaveLength(43);
    expect(decodeBase64Url(encoded)).toEqual(bytes);
  });

  it('rejects wrong lengths, padding and non-canonical trailing bits', () => {
    expect(decodeBase64Url(`${TRANSFER_ID}=`)).toBeNull();
    expect(decodeBase64Url('short')).toBeNull();
    // 43 base64url characters carry 258 bits; a 32-byte token must leave the final two bits zero.
    expect(decodeBase64Url(`${'A'.repeat(42)}B`)).toBeNull();
    expect(decodeBase64Url(`${'A'.repeat(42)}+`)).toBeNull();
  });
});

describe('invitation fragments', () => {
  it('builds and parses the canonical join fragment', () => {
    const fragment = buildInvitationFragment(TRANSFER_ID, PAIRING_SECRET);

    expect(fragment).toBe(`#/join/${TRANSFER_ID}.${PAIRING_SECRET}`);
    expect(parseInvitationFragment(fragment)).toEqual({
      transferId: TRANSFER_ID,
      pairingSecret: PAIRING_SECRET,
    });
  });

  it('rejects query-string secrets, extra path segments and malformed tokens', () => {
    expect(parseInvitationFragment(`#/join?a=${TRANSFER_ID}&s=${PAIRING_SECRET}`)).toBeNull();
    expect(parseInvitationFragment(`#/join/${TRANSFER_ID}.${PAIRING_SECRET}/extra`)).toBeNull();
    expect(parseInvitationFragment(`#/join/${TRANSFER_ID}.short`)).toBeNull();
  });

  it('refuses to build invitations with non-256-bit or non-canonical tokens', () => {
    const nonCanonical = `${'A'.repeat(42)}B`;
    expect(() => buildInvitationFragment('short', PAIRING_SECRET)).toThrow(/256-bit/);
    expect(() => buildInvitationFragment(TRANSFER_ID, 'short')).toThrow(/256-bit/);
    expect(() => buildInvitationFragment(nonCanonical, PAIRING_SECRET)).toThrow(/canonical/);
    expect(() => buildInvitationFragment(TRANSFER_ID, nonCanonical)).toThrow(/canonical/);
  });

  it('strips the fragment with replaceState while preserving path and query', () => {
    const replaceState = vi.fn();

    stripFragmentFromHistory({ replaceState }, { pathname: '/', search: '?utm_source=test' });

    expect(replaceState).toHaveBeenCalledWith(null, '', '/?utm_source=test');
  });
});

describe('pairing secret generation', () => {
  it('requests exactly 32 random bytes from the injected secure RNG', () => {
    const getRandomValues = vi.fn((array: Uint8Array) => {
      array.fill(0xab);
      return array;
    });

    const secret = generatePairingSecret({
      getRandomValues: getRandomValues as Crypto['getRandomValues'],
    });

    expect(getRandomValues).toHaveBeenCalledOnce();
    expect(getRandomValues.mock.calls[0]?.[0]).toHaveLength(32);
    expect(secret).toEqual(new Uint8Array(32).fill(0xab));
  });

  it('fails closed when no secure RNG is available', () => {
    expect(() => generatePairingSecret(null)).toThrow(/secure random/);
  });

  it('wipes byte buffers in place', () => {
    const secret = new Uint8Array([1, 2, 3, 4]);
    wipeBytes(secret);
    expect(secret).toEqual(new Uint8Array(4));
  });
});
