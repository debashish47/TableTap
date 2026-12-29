import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QrLandingPage } from './QrLandingPage';

function renderQR(token: string) {
  return render(
    <MemoryRouter initialEntries={[`/q/${token}`]}>
      <Routes>
        <Route path="/q/:qrToken" element={<QrLandingPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('QrLandingPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('displays restaurant and table display name for a valid QR token', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          data: {
            restaurant: { id: 'r-1', name: 'Spice Garden' },
            table: { id: 't-12', display_name: 'Table 12' },
            ordering_available: true,
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    renderQR('opaque-valid-token-12345');

    await waitFor(() => {
      expect(screen.getByText('Spice Garden')).toBeInTheDocument();
    });
    expect(screen.getByText('Table 12')).toBeInTheDocument();
    expect(screen.getByText('Table verified')).toBeInTheDocument();
  });

  it('shows unavailable state for an invalid or disabled QR token', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          error: {
            code: 'QR_NOT_FOUND',
            message: 'This QR code is invalid or unavailable.',
            details: [],
          },
        }),
        { status: 404, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    renderQR('bad-token');

    await waitFor(() => {
      expect(screen.getByText('QR Code Unavailable')).toBeInTheDocument();
    });
    expect(screen.getByText('This QR code is invalid or unavailable.')).toBeInTheDocument();
  });
});
