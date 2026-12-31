export type CapabilityId =
  | 'secure-context'
  | 'webrtc'
  | 'web-crypto'
  | 'indexed-db'
  | 'file-api'
  | 'opfs'
  | 'file-system-access';

export interface CapabilityReport {
  readonly id: CapabilityId;
  readonly label: string;
  readonly description: string;
  readonly required: boolean;
  readonly available: boolean;
  readonly unavailableNote: string;
}

export interface BrowserReadiness {
  readonly capabilities: readonly CapabilityReport[];
  readonly requiredAvailable: number;
  readonly requiredTotal: number;
  readonly ready: boolean;
}

/**
 * Narrow runtime view used for capability detection. Keeping this structural makes
 * the detector testable without mutating browser globals.
 */
export interface CapabilityEnvironment {
  readonly isSecureContext?: unknown;
  readonly RTCPeerConnection?: unknown;
  readonly crypto?: unknown;
  readonly indexedDB?: unknown;
  readonly navigator?:
    | {
        readonly storage?: { readonly getDirectory?: unknown } | undefined;
      }
    | undefined;
  readonly showSaveFilePicker?: unknown;
  readonly File?: unknown;
  readonly Blob?: unknown;
  readonly ArrayBuffer?: unknown;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function hasWebRTCDataChannel(environment: CapabilityEnvironment): boolean {
  const PeerConnection = environment.RTCPeerConnection;
  if (typeof PeerConnection !== 'function') {
    return false;
  }
  const prototype: unknown = PeerConnection.prototype;
  return isRecord(prototype) && typeof prototype.createDataChannel === 'function';
}

const REQUIRED_SUBTLE_METHODS = [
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

function hasWebCrypto(environment: CapabilityEnvironment): boolean {
  const crypto = environment.crypto;
  if (!isRecord(crypto)) {
    return false;
  }
  const subtle = crypto.subtle;
  return (
    isRecord(subtle) &&
    REQUIRED_SUBTLE_METHODS.every((method) => typeof subtle[method] === 'function') &&
    typeof crypto.getRandomValues === 'function'
  );
}

export function readBrowserEnvironment(): CapabilityEnvironment {
  const scope: unknown = globalThis;
  if (!isRecord(scope)) {
    return {};
  }
  const navigatorValue = scope.navigator;
  const navigator = isRecord(navigatorValue)
    ? {
        storage: isRecord(navigatorValue.storage)
          ? { getDirectory: navigatorValue.storage.getDirectory }
          : undefined,
      }
    : undefined;
  return {
    isSecureContext: scope.isSecureContext,
    RTCPeerConnection: scope.RTCPeerConnection,
    crypto: scope.crypto,
    indexedDB: scope.indexedDB,
    navigator,
    showSaveFilePicker: scope.showSaveFilePicker,
    File: scope.File,
    Blob: scope.Blob,
    ArrayBuffer: scope.ArrayBuffer,
  };
}

export function inspectBrowserCapabilities(environment: CapabilityEnvironment): BrowserReadiness {
  const storage = environment.navigator;
  const capabilities: CapabilityReport[] = [
    {
      id: 'secure-context',
      label: 'Secure context',
      description: 'HTTPS or localhost — required before browsers expose Web Crypto and WebRTC.',
      required: true,
      available: environment.isSecureContext === true,
      unavailableNote: 'Open PeerDrop over HTTPS (or localhost during development).',
    },
    {
      id: 'webrtc',
      label: 'WebRTC DataChannel',
      description:
        'Browser-to-browser transport with built-in ordering, reliability and backpressure.',
      required: true,
      available: hasWebRTCDataChannel(environment),
      unavailableNote: 'This browser does not expose RTCPeerConnection.createDataChannel.',
    },
    {
      id: 'web-crypto',
      label: 'Web Crypto',
      description: 'Native ECDH P-256, HKDF-SHA-256, AES-256-GCM and cryptographic randomness.',
      required: true,
      available: hasWebCrypto(environment),
      unavailableNote: 'SubtleCrypto with key agreement and random values is unavailable.',
    },
    {
      id: 'indexed-db',
      label: 'IndexedDB',
      description:
        'Local-only metadata and recovery bookkeeping. Never used for pairing secrets or keys.',
      required: true,
      available: environment.indexedDB !== undefined && environment.indexedDB !== null,
      unavailableNote: 'IndexedDB is unavailable, so local session metadata cannot be kept.',
    },
    {
      id: 'file-api',
      label: 'File & Blob API',
      description: 'Bounded reads from selected files and browser-native download fallback.',
      required: true,
      available:
        typeof environment.File === 'function' &&
        typeof environment.Blob === 'function' &&
        typeof environment.ArrayBuffer === 'function',
      unavailableNote: 'This browser lacks the File, Blob, or ArrayBuffer APIs.',
    },
    {
      id: 'opfs',
      label: 'Origin Private File System',
      description: 'Optional local staging for partial files while a transfer is in progress.',
      required: false,
      available: typeof storage?.storage?.getDirectory === 'function',
      unavailableNote: 'Optional. PeerDrop will use the memory-bounded Blob fallback instead.',
    },
    {
      id: 'file-system-access',
      label: 'Direct-to-disk save',
      description:
        'Optional streaming write to a destination you choose. Availability varies by browser.',
      required: false,
      available: typeof environment.showSaveFilePicker === 'function',
      unavailableNote:
        'Optional. Completed files fall back to a browser download with a memory warning.',
    },
  ];

  const required = capabilities.filter((capability) => capability.required);
  const requiredAvailable = required.filter((capability) => capability.available).length;

  return {
    capabilities,
    requiredAvailable,
    requiredTotal: required.length,
    ready: requiredAvailable === required.length,
  };
}
