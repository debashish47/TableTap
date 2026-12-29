import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider } from '../lib/auth';
import { KitchenPage } from './KitchenPage';

describe('KitchenPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('allows kitchen staff to accept incoming orders', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/staff/auth/me') {
        return new Response(
          JSON.stringify({
            data: {
              id: 'k-1',
              restaurant_id: 'r-1',
              restaurant_slug: 'bistro',
              name: 'Chef',
              role: 'KITCHEN',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/staff/orders' && (!init?.method || init.method === 'GET')) {
        return new Response(
          JSON.stringify({
            data: [
              {
                order_id: 'ord-1',
                restaurant_id: 'r-1',
                table_session_id: 'ts-1',
                table_display_name: 'Table 4',
                order_number: 1001,
                status: 'PLACED',
                currency: 'INR',
                subtotal_minor: 18000,
                tax_minor: 900,
                service_charge_minor: 0,
                discount_minor: 0,
                total_minor: 18900,
                items: [
                  {
                    id: 'oi-1',
                    item_name: 'Classic Burger',
                    quantity: 1,
                    base_unit_price_minor: 18000,
                    customization_total_minor: 0,
                    final_unit_price_minor: 18000,
                    line_total_minor: 18000,
                    options: [],
                  },
                ],
                created_at: '2026-12-29T10:00:00Z',
                updated_at: '2026-12-29T10:00:00Z',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/staff/orders/ord-1/status' && init?.method === 'PATCH') {
        return new Response(
          JSON.stringify({
            data: {
              order_id: 'ord-1',
              restaurant_id: 'r-1',
              table_session_id: 'ts-1',
              order_number: 1001,
              status: 'ACCEPTED',
              currency: 'INR',
              subtotal_minor: 18000,
              tax_minor: 900,
              service_charge_minor: 0,
              discount_minor: 0,
              total_minor: 18900,
              items: [],
              created_at: '2026-12-29T10:00:00Z',
              updated_at: '2026-12-29T10:01:00Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      throw new Error(`Unexpected URL: ${url}`);
    });

    render(
      <AuthProvider>
        <KitchenPage />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText(/Order #1001/)).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /^accept$/i }));

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /start preparing/i })).toBeInTheDocument();
    });
  });
});
