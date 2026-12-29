import { useEffect } from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { CartProvider, useCart } from '../lib/cart';
import { CartPage } from './CartPage';

function SeedCart() {
  const { addItem } = useCart();
  useEffect(() => {
    addItem({
      menuItemId: 'i-1',
      name: 'Classic Burger',
      currency: 'INR',
      basePriceMinor: 18000,
      options: [{ id: 'o-1', groupName: 'Size', name: 'Large', priceDeltaMinor: 5000 }],
      specialInstructions: '',
    });
  }, [addItem]);
  return null;
}

describe('CartPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('sends Idempotency-Key and confirms server-calculated order', async () => {
    let seenIdempotencyKey: string | null = null;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/table-sessions/current') {
        return new Response(
          JSON.stringify({
            data: {
              table_session_id: 'ts-1',
              restaurant_id: 'r-1',
              restaurant_name: 'Spice Garden',
              table: { id: 't-1', display_name: 'Table 1' },
              status: 'ACTIVE',
              membership_id: 'm-1',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/orders' && init?.method === 'POST') {
        const headers = new Headers(init.headers);
        seenIdempotencyKey = headers.get('Idempotency-Key');
        return new Response(
          JSON.stringify({
            data: {
              order_id: 'ord-1',
              restaurant_id: 'r-1',
              table_session_id: 'ts-1',
              order_number: 1001,
              status: 'PLACED',
              currency: 'INR',
              subtotal_minor: 23000,
              tax_minor: 1150,
              service_charge_minor: 0,
              discount_minor: 0,
              total_minor: 24150,
              items: [],
              created_at: '2026-12-29T10:00:00Z',
              updated_at: '2026-12-29T10:00:00Z',
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        );
      }
      throw new Error(`Unexpected URL: ${url}`);
    });

    render(
      <MemoryRouter initialEntries={['/cart']}>
        <CartProvider>
          <SeedCart />
          <Routes>
            <Route path="/cart" element={<CartPage />} />
            <Route path="/orders" element={<div>Orders Confirmed</div>} />
          </Routes>
        </CartProvider>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText('Classic Burger')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /place order/i }));

    await waitFor(() => {
      expect(screen.getByText('Orders Confirmed')).toBeInTheDocument();
    });
    expect(seenIdempotencyKey).toBeTruthy();
  });
});
