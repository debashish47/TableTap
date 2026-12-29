import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider } from '../lib/auth';
import { StaffLoginPage } from './StaffLoginPage';

function renderLogin() {
  return render(
    <MemoryRouter initialEntries={['/staff/login']}>
      <AuthProvider>
        <Routes>
          <Route path="/staff/login" element={<StaffLoginPage />} />
          <Route path="/staff/tables" element={<div>Tables Dashboard</div>} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe('StaffLoginPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('signs in and navigates to tables dashboard', async () => {
    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            error: { code: 'UNAUTHORIZED', message: 'Authentication is required.', details: [] },
          }),
          { status: 401, headers: { 'Content-Type': 'application/json' } },
        ),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            data: {
              staff: {
                id: 'u-1',
                restaurant_id: 'r-1',
                restaurant_slug: 'bistro',
                name: 'Ada',
                role: 'ADMIN',
              },
              csrf_token: 'csrf-123',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      );

    renderLogin();

    fireEvent.change(screen.getByLabelText(/restaurant slug/i), { target: { value: 'bistro' } });
    fireEvent.change(screen.getByLabelText(/mobile number/i), {
      target: { value: '+919999900001' },
    });
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: 'StrongPass1!' } });
    fireEvent.click(screen.getByRole('button', { name: /sign in/i }));

    await waitFor(() => {
      expect(screen.getByText('Tables Dashboard')).toBeInTheDocument();
    });
  });

  it('shows generic error on invalid credentials', async () => {
    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            error: { code: 'UNAUTHORIZED', message: 'Authentication is required.', details: [] },
          }),
          { status: 401, headers: { 'Content-Type': 'application/json' } },
        ),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            error: { code: 'INVALID_CREDENTIALS', message: 'Invalid credentials.', details: [] },
          }),
          { status: 401, headers: { 'Content-Type': 'application/json' } },
        ),
      );

    renderLogin();

    fireEvent.change(screen.getByLabelText(/restaurant slug/i), { target: { value: 'bistro' } });
    fireEvent.change(screen.getByLabelText(/mobile number/i), {
      target: { value: '+919999900001' },
    });
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: 'WrongPassword!' } });
    fireEvent.click(screen.getByRole('button', { name: /sign in/i }));

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Invalid credentials.');
    });
  });
});
