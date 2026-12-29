import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { ApiError, fetchCurrentTableSession, placeOrder } from '../lib/api';
import { useCart } from '../lib/cart';
import { formatMoneyMinor } from '../lib/money';

export function CartPage() {
  const {
    items,
    idempotencyKey,
    estimatedSubtotalMinor,
    currency,
    updateQuantity,
    removeItem,
    clear,
  } = useCart();
  const navigate = useNavigate();

  const [orderNote, setOrderNote] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handlePlaceOrder() {
    setError(null);
    setSubmitting(true);
    try {
      const session = await fetchCurrentTableSession();
      if (!session || session.status !== 'ACTIVE') {
        setError(
          'Your table session is closed or inactive. Please ask your waiter for assistance.',
        );
        return;
      }

      const ord = await placeOrder(
        {
          table_session_id: session.table_session_id,
          special_instructions: orderNote.trim(),
          items: items.map((item) => ({
            menu_item_id: item.menuItemId,
            quantity: item.quantity,
            selected_option_ids: item.options.map((o) => o.id),
            special_instructions: item.specialInstructions,
          })),
        },
        idempotencyKey,
      );
      clear();
      navigate('/orders', { state: { placedOrderNumber: ord.order_number } });
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Unable to place your order right now.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  if (items.length === 0) {
    return (
      <Card className="text-center">
        <h1 className="text-lg font-bold text-stone-900">Your cart is empty</h1>
        <p className="mt-1 text-sm text-stone-600">Browse the menu to add dishes to your order.</p>
        <Link
          to="/menu"
          className="mt-4 inline-flex rounded-xl bg-amber-600 px-4 py-2 text-sm font-semibold text-white hover:bg-amber-700"
        >
          Back to Menu
        </Link>
      </Card>
    );
  }

  return (
    <div className="space-y-4">
      <Card>
        <div className="flex items-center justify-between">
          <h1 className="text-lg font-bold text-stone-900">Your Order</h1>
          <Link to="/menu" className="text-xs font-semibold text-amber-700 hover:underline">
            Add more items
          </Link>
        </div>

        <ul className="mt-4 divide-y divide-stone-100">
          {items.map((item) => {
            const delta = item.options.reduce((d, o) => d + o.priceDeltaMinor, 0);
            const lineEst = (item.basePriceMinor + delta) * item.quantity;
            return (
              <li key={item.key} className="py-3 first:pt-0 last:pb-0">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <p className="text-sm font-semibold text-stone-900">{item.name}</p>
                    {item.options.length > 0 && (
                      <p className="text-xs text-stone-500">
                        {item.options.map((o) => o.name).join(', ')}
                      </p>
                    )}
                    {item.specialInstructions && (
                      <p className="text-xs italic text-stone-500">{item.specialInstructions}</p>
                    )}
                  </div>
                  <p className="text-sm font-semibold text-stone-900">
                    {formatMoneyMinor(lineEst, item.currency)}
                  </p>
                </div>

                <div className="mt-2 flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Button
                      variant="secondary"
                      className="px-2.5 py-1 text-xs"
                      aria-label={`Decrease ${item.name}`}
                      onClick={() => updateQuantity(item.key, item.quantity - 1)}
                    >
                      −
                    </Button>
                    <span className="w-6 text-center text-sm font-semibold">{item.quantity}</span>
                    <Button
                      variant="secondary"
                      className="px-2.5 py-1 text-xs"
                      aria-label={`Increase ${item.name}`}
                      onClick={() => updateQuantity(item.key, item.quantity + 1)}
                    >
                      +
                    </Button>
                  </div>
                  <button
                    type="button"
                    className="text-xs font-medium text-rose-700 hover:underline"
                    onClick={() => removeItem(item.key)}
                  >
                    Remove
                  </button>
                </div>
              </li>
            );
          })}
        </ul>

        <div className="mt-4 border-t border-stone-100 pt-4">
          <label htmlFor="order-note" className="block text-xs font-medium text-stone-600">
            Order note for the kitchen (optional)
          </label>
          <input
            id="order-note"
            type="text"
            maxLength={300}
            placeholder="e.g. Bring starters together"
            value={orderNote}
            onChange={(e) => setOrderNote(e.target.value)}
            className="mt-1 block w-full rounded-xl border border-stone-300 px-3 py-2 text-sm"
          />
        </div>

        <div className="mt-4 flex items-center justify-between border-t border-stone-100 pt-4 text-sm">
          <div>
            <p className="font-semibold text-stone-900">Estimated Subtotal</p>
            <p className="text-xs text-stone-500">
              Final prices and tax are calculated on the server.
            </p>
          </div>
          <p className="text-lg font-bold text-stone-900">
            {formatMoneyMinor(estimatedSubtotalMinor, currency)}
          </p>
        </div>

        {error && (
          <div
            role="alert"
            className="mt-3 rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-800"
          >
            {error}
          </div>
        )}

        <Button
          className="mt-4 w-full"
          disabled={submitting}
          onClick={() => void handlePlaceOrder()}
        >
          {submitting ? 'Placing order…' : 'Place Order'}
        </Button>
      </Card>
    </div>
  );
}
