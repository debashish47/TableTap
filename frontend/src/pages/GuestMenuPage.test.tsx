import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { CartProvider } from '../lib/cart';
import { GuestMenuPage } from './GuestMenuPage';

describe('GuestMenuPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('enforces required customization group and updates integer price estimate', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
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
      if (url === '/api/v1/restaurants/r-1/menu') {
        return new Response(
          JSON.stringify({
            data: {
              restaurant_id: 'r-1',
              categories: [
                {
                  id: 'c-1',
                  name: 'Burgers',
                  display_order: 1,
                  items: [
                    {
                      id: 'i-1',
                      restaurant_id: 'r-1',
                      category_id: 'c-1',
                      name: 'Classic Burger',
                      description: 'Grilled patty',
                      price_minor: 18000,
                      currency: 'INR',
                      is_available: true,
                      display_order: 1,
                    },
                  ],
                },
              ],
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/menu/items/i-1') {
        return new Response(
          JSON.stringify({
            data: {
              id: 'i-1',
              restaurant_id: 'r-1',
              category_id: 'c-1',
              name: 'Classic Burger',
              description: 'Grilled patty',
              price_minor: 18000,
              currency: 'INR',
              is_available: true,
              display_order: 1,
              customization_groups: [
                {
                  id: 'g-1',
                  menu_item_id: 'i-1',
                  name: 'Size',
                  selection_type: 'SINGLE',
                  min_select: 1,
                  max_select: 1,
                  required: true,
                  display_order: 1,
                  options: [
                    {
                      id: 'o-1',
                      group_id: 'g-1',
                      name: 'Regular',
                      price_delta_minor: 0,
                      is_available: true,
                      display_order: 1,
                    },
                    {
                      id: 'o-2',
                      group_id: 'g-1',
                      name: 'Large',
                      price_delta_minor: 5000,
                      is_available: true,
                      display_order: 2,
                    },
                  ],
                },
              ],
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      throw new Error(`Unexpected URL: ${url}`);
    });

    render(
      <MemoryRouter>
        <CartProvider>
          <GuestMenuPage />
        </CartProvider>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText('Classic Burger')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /customize/i }));

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /select required options/i })).toBeDisabled();
    });

    fireEvent.click(screen.getByRole('button', { name: /large/i }));

    expect(screen.getByText('₹230.00')).toBeInTheDocument();
    const addBtn = screen.getByRole('button', { name: /add to cart/i });
    expect(addBtn).not.toBeDisabled();
    fireEvent.click(addBtn);

    await waitFor(() => {
      expect(screen.getByText(/view cart \(1 item\)/i)).toBeInTheDocument();
    });
  });
});
