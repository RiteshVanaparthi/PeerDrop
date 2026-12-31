import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from './App';

function jsonResponse(body: unknown, ok = true): Response {
  return {
    ok,
    json: () => Promise.resolve(body),
  } as unknown as Response;
}

const ONLINE_BODY = { status: 'ok', service: 'peerdrop-signaling' };

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('App shell', () => {
  it('renders the product promise, trust architecture and readiness report', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse(ONLINE_BODY)));

    render(<App />);

    expect(
      screen.getByRole('heading', { level: 1, name: /Send files device to device/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'Privacy is an architecture, not a setting.' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('list', { name: 'Detected browser capabilities' })).toBeInTheDocument();
    expect(
      screen.getByText(/Pairing and live transfer sessions are not enabled/i),
    ).toBeInTheDocument();
    await screen.findByLabelText('Signaling online health check');
  });

  it('reports an unavailable signaling service and recovers through Retry', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({}, false))
      .mockResolvedValueOnce(jsonResponse(ONLINE_BODY));
    vi.stubGlobal('fetch', fetchMock);
    const user = userEvent.setup();

    render(<App />);

    await screen.findByLabelText('Signaling unreachable health check');
    await user.click(screen.getByRole('button', { name: 'Retry signaling health check' }));

    await screen.findByLabelText('Signaling online health check');
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock).toHaveBeenCalledWith(
      '/healthz',
      expect.objectContaining({ cache: 'no-store', credentials: 'omit' }),
    );
  });

  it('opens an accessible security-model dialog and closes it', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse(ONLINE_BODY)));
    const user = userEvent.setup();

    render(<App />);

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Security model' }));

    const dialog = await screen.findByRole('dialog', { name: /The trust model, plainly stated/i });
    expect(dialog).toBeInTheDocument();
    expect(within(dialog).getByText(/compromised origin/i)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Close security model' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('re-runs local capability detection without making a network request', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(ONLINE_BODY));
    vi.stubGlobal('fetch', fetchMock);
    const user = userEvent.setup();

    render(<App />);
    await screen.findByLabelText('Signaling online health check');

    await user.click(screen.getByRole('button', { name: 'Re-run check' }));

    expect(screen.getByRole('list', { name: 'Detected browser capabilities' })).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
