import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider } from '../lib/auth';
import { TablesPage } from './TablesPage';

function mockFetchByPath(handlers: Record<string, () => Response>) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const url =
      typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
    const key = Object.keys(handlers).find((prefix) => url.startsWith(prefix));
    if (!key) {
      throw new Error(`Unexpected fetch URL: ${url}`);
    }
    return handlers[key]();
  });
}

describe('TablesPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('allows admin to create a table and displays printable QR SVG once', async () => {
    mockFetchByPath({
      '/api/v1/staff/auth/me': () =>
        new Response(
          JSON.stringify({
            data: {
              id: 'u-1',
              restaurant_id: 'r-1',
              restaurant_slug: 'bistro',
              name: 'Ada',
              role: 'ADMIN',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      '/api/v1/staff/tables': () =>
        new Response(JSON.stringify({ data: [] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
    });

    const spy = vi.mocked(globalThis.fetch);
    const baseImpl = spy.getMockImplementation()!;
    spy.mockImplementation(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/staff/tables' && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            data: {
              table: {
                id: 't-1',
                restaurant_id: 'r-1',
                table_number: '7',
                display_name: 'Table 7',
                is_active: true,
                created_at: '2026-12-29T08:00:00Z',
                updated_at: '2026-12-29T08:00:00Z',
              },
              qr_token: 'opaque-token-one-time-secret',
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return baseImpl(input, init);
    });

    render(
      <AuthProvider>
        <TablesPage />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /create table/i })).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/table number/i), { target: { value: '7' } });
    fireEvent.click(screen.getByRole('button', { name: /create table/i }));

    await waitFor(() => {
      expect(screen.getByText('QR Code — Table 7')).toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: /print qr/i })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /open guest page/i })).toHaveAttribute(
      'href',
      expect.stringContaining('/q/opaque-token-one-time-secret'),
    );
    expect(screen.getByRole('button', { name: /copy link/i })).toBeInTheDocument();
    expect(document.querySelector('svg')).toBeInTheDocument();
  });

  it('hides table mutation controls for waiters', async () => {
    mockFetchByPath({
      '/api/v1/staff/auth/me': () =>
        new Response(
          JSON.stringify({
            data: {
              id: 'u-2',
              restaurant_id: 'r-1',
              restaurant_slug: 'bistro',
              name: 'Ben',
              role: 'WAITER',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      '/api/v1/staff/tables': () =>
        new Response(
          JSON.stringify({
            data: [
              {
                id: 't-1',
                restaurant_id: 'r-1',
                table_number: '1',
                display_name: 'Table 1',
                is_active: true,
                created_at: '2026-12-29T08:00:00Z',
                updated_at: '2026-12-29T08:00:00Z',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
    });

    render(
      <AuthProvider>
        <TablesPage />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText('Table 1')).toBeInTheDocument();
    });
    expect(screen.queryByRole('button', { name: /create table/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /regenerate qr/i })).not.toBeInTheDocument();
  });
});
