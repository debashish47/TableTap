import { fireEvent, render, screen, waitFor } from '@testing-library/react';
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

  it('completes guest registration, OTP verification, and table activation flow', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url.startsWith('/api/v1/public/qr/')) {
        return new Response(
          JSON.stringify({
            data: {
              restaurant: { id: 'r-1', name: 'Spice Garden' },
              table: { id: 't-12', display_name: 'Table 12' },
              ordering_available: true,
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/customers/me') {
        return new Response(
          JSON.stringify({
            error: { code: 'UNAUTHORIZED', message: 'Auth required', details: [] },
          }),
          { status: 401, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/auth/register') {
        return new Response(
          JSON.stringify({
            data: {
              verification_id: 'ch-1',
              masked_phone_number: '+91******3210',
              otp_expires_at: '2026-12-29T10:05:00Z',
              resend_available_at: '2026-12-29T10:00:30Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/auth/verify-otp') {
        return new Response(
          JSON.stringify({
            data: {
              customer: {
                id: 'c-1',
                name: 'Aarav',
                masked_phone: '+91******3210',
                profile_complete: true,
              },
              authenticated: true,
              csrf_token: 'cust-csrf-1',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/table-sessions/activate') {
        return new Response(
          JSON.stringify({
            data: {
              table_session_id: 'ts-1',
              restaurant_id: 'r-1',
              restaurant_name: 'Spice Garden',
              table: { id: 't-12', display_name: 'Table 12' },
              status: 'ACTIVE',
              membership_id: 'm-1',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      throw new Error(`Unexpected URL: ${url}`);
    });

    renderQR('opaque-valid-token-12345');

    await waitFor(() => {
      expect(screen.getByText('Spice Garden')).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/full name/i), { target: { value: 'Aarav' } });
    fireEvent.change(screen.getByLabelText(/mobile number/i), {
      target: { value: '+919876543210' },
    });
    fireEvent.change(screen.getByLabelText(/date of birth/i), { target: { value: '1998-04-12' } });
    fireEvent.click(screen.getByRole('button', { name: /send verification code/i }));

    await waitFor(() => {
      expect(screen.getByText('Enter verification code')).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/verification code/i), { target: { value: '123456' } });
    fireEvent.click(screen.getByRole('button', { name: /verify code/i }));

    await waitFor(() => {
      expect(screen.getByText('Enter table activation key')).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/table activation key/i), {
      target: { value: '482193' },
    });
    fireEvent.click(screen.getByRole('button', { name: /join table/i }));

    await waitFor(() => {
      expect(screen.getByText(/checked in at Table 12/i)).toBeInTheDocument();
    });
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
