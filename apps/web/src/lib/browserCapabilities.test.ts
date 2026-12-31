import { describe, expect, it } from 'vitest';
import { inspectBrowserCapabilities, type CapabilityEnvironment } from './browserCapabilities';

class FakePeerConnection {
  createDataChannel(): void {}
}

function completeSubtle(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    generateKey: () => undefined,
    importKey: () => undefined,
    exportKey: () => undefined,
    deriveBits: () => undefined,
    deriveKey: () => undefined,
    digest: () => undefined,
    sign: () => undefined,
    verify: () => undefined,
    encrypt: () => undefined,
    decrypt: () => undefined,
    ...overrides,
  };
}

function completeEnvironment(
  overrides: Partial<CapabilityEnvironment> = {},
): CapabilityEnvironment {
  return {
    isSecureContext: true,
    RTCPeerConnection: FakePeerConnection,
    crypto: {
      subtle: completeSubtle(),
      getRandomValues: () => undefined,
    },
    indexedDB: {},
    navigator: { storage: { getDirectory: () => undefined } },
    showSaveFilePicker: () => undefined,
    File: class {},
    Blob: class {},
    ArrayBuffer: class {},
    ...overrides,
  };
}

describe('inspectBrowserCapabilities', () => {
  it('reports ready when every required capability exists', () => {
    const result = inspectBrowserCapabilities(completeEnvironment());

    expect(result.ready).toBe(true);
    expect(result.requiredAvailable).toBe(5);
    expect(result.requiredTotal).toBe(5);
    expect(result.capabilities.every((capability) => capability.available)).toBe(true);
  });

  it('treats OPFS and File System Access as optional capabilities', () => {
    const result = inspectBrowserCapabilities(
      completeEnvironment({
        navigator: undefined,
        showSaveFilePicker: undefined,
      }),
    );

    expect(result.ready).toBe(true);
    expect(result.capabilities.find((item) => item.id === 'opfs')?.available).toBe(false);
    expect(result.capabilities.find((item) => item.id === 'file-system-access')?.available).toBe(
      false,
    );
  });

  it('fails readiness when the context is not secure', () => {
    const result = inspectBrowserCapabilities(completeEnvironment({ isSecureContext: false }));

    expect(result.ready).toBe(false);
    expect(result.requiredAvailable).toBe(4);
  });

  it('requires a real createDataChannel method on RTCPeerConnection', () => {
    const withoutDataChannel = inspectBrowserCapabilities(
      completeEnvironment({ RTCPeerConnection: class {} }),
    );
    const nonConstructor = inspectBrowserCapabilities(
      completeEnvironment({ RTCPeerConnection: {} }),
    );

    expect(withoutDataChannel.ready).toBe(false);
    expect(nonConstructor.ready).toBe(false);
  });

  it('requires all Web Crypto methods used by the handshake and transfer design', () => {
    const missingMethod = [
      'generateKey',
      'importKey',
      'exportKey',
      'deriveBits',
      'deriveKey',
      'digest',
      'sign',
      'verify',
      'encrypt',
      'decrypt',
    ] as const;

    for (const method of missingMethod) {
      const result = inspectBrowserCapabilities(
        completeEnvironment({
          crypto: {
            subtle: completeSubtle({ [method]: undefined }),
            getRandomValues: () => undefined,
          },
        }),
      );

      expect(result.ready).toBe(false);
      expect(result.capabilities.find((item) => item.id === 'web-crypto')?.available).toBe(false);
    }

    const noRng = inspectBrowserCapabilities(
      completeEnvironment({
        crypto: {
          subtle: completeSubtle(),
          getRandomValues: undefined,
        },
      }),
    );
    expect(noRng.ready).toBe(false);
    expect(noRng.capabilities.find((item) => item.id === 'web-crypto')?.available).toBe(false);
  });

  it('marks IndexedDB and File APIs as required', () => {
    const noIndexedDb = inspectBrowserCapabilities(completeEnvironment({ indexedDB: undefined }));
    const noFileApi = inspectBrowserCapabilities(completeEnvironment({ Blob: undefined }));

    expect(noIndexedDb.ready).toBe(false);
    expect(noIndexedDb.capabilities.find((item) => item.id === 'indexed-db')?.available).toBe(
      false,
    );
    expect(noFileApi.ready).toBe(false);
    expect(noFileApi.capabilities.find((item) => item.id === 'file-api')?.available).toBe(false);
  });
});
