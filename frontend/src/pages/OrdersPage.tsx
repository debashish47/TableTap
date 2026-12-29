import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import { ApiError, fetchMyOrders, type Order } from '../lib/api';
import { formatMoneyMinor } from '../lib/money';
import { useRealtimeSync } from '../lib/realtime';

function statusTone(status: string): 'neutral' | 'success' | 'warning' | 'danger' {
  switch (status) {
    case 'SERVED':
    case 'READY':
      return 'success';
    case 'REJECTED':
    case 'CANCELLED':
      return 'danger';
    case 'ACCEPTED':
    case 'PREPARING':
    case 'PLACED':
      return 'warning';
    default:
      return 'neutral';
  }
}

export function OrdersPage() {
  const location = useLocation();
  const placedOrderNumber = (location.state as { placedOrderNumber?: number } | null)
    ?.placedOrderNumber;

  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const list = await fetchMyOrders(signal);
      setOrders(list);
    } catch (err) {
      if (!signal?.aborted) {
        setError(err instanceof ApiError ? err.message : 'Unable to load orders.');
      }
    } finally {
      if (!signal?.aborted) {
        setLoading(false);
      }
    }
  }, []);

  const live = useRealtimeSync('/api/v1/customer/ws', () => {
    void load();
  });

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    const interval = window.setInterval(
      () => {
        void load(controller.signal);
      },
      live ? 15000 : 5000,
    );
    return () => {
      controller.abort();
      window.clearInterval(interval);
    };
  }, [load, live]);

  return (
    <div className="space-y-4">
      {placedOrderNumber && (
        <Card className="border-emerald-300 bg-emerald-50/50">
          <StatusBadge label="Order placed" tone="success" />
          <h1 className="mt-2 text-lg font-bold text-stone-900">
            Order #{placedOrderNumber} confirmed!
          </h1>
          <p className="text-sm text-stone-600">
            Your order has been saved. You can refresh this page at any time to check its status.
          </p>
        </Card>
      )}

      <Card>
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-bold text-stone-900">My Orders</h2>
            <StatusBadge label={live ? 'Live' : 'Polling'} tone={live ? 'success' : 'neutral'} />
          </div>
          <div className="flex gap-2">
            <Link
              to="/menu"
              className="text-xs font-semibold text-amber-700 hover:underline self-center"
            >
              Menu
            </Link>
            <Button variant="secondary" className="px-3 py-1 text-xs" onClick={() => void load()}>
              Refresh
            </Button>
          </div>
        </div>

        {error && (
          <div
            role="alert"
            className="mt-3 rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-800"
          >
            {error}
          </div>
        )}

        {loading ? (
          <p className="mt-4 text-sm text-stone-600">Loading orders…</p>
        ) : orders.length === 0 ? (
          <p className="mt-4 text-sm text-stone-500">You haven&apos;t placed any orders yet.</p>
        ) : (
          <div className="mt-4 space-y-4">
            {orders.map((ord) => (
              <div key={ord.order_id} className="rounded-xl border border-stone-200 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <p className="text-sm font-bold text-stone-900">Order #{ord.order_number}</p>
                    <p className="text-xs text-stone-500">
                      {ord.table_display_name ?? 'Table'} ·{' '}
                      {new Date(ord.created_at).toLocaleTimeString()}
                    </p>
                  </div>
                  <StatusBadge label={ord.status} tone={statusTone(ord.status)} />
                </div>

                {ord.rejection_reason && (
                  <p className="mt-2 rounded-lg bg-rose-50 px-2.5 py-1.5 text-xs text-rose-800">
                    Reason: {ord.rejection_reason}
                  </p>
                )}

                <ul className="mt-3 divide-y divide-stone-100 text-sm">
                  {ord.items.map((it) => (
                    <li key={it.id} className="flex justify-between gap-3 py-1.5">
                      <div>
                        <span className="font-medium text-stone-900">
                          {it.quantity}× {it.item_name}
                        </span>
                        {it.options.length > 0 && (
                          <p className="text-xs text-stone-500">
                            {it.options.map((o) => o.option_name).join(', ')}
                          </p>
                        )}
                      </div>
                      <span className="text-stone-800">
                        {formatMoneyMinor(it.line_total_minor, ord.currency)}
                      </span>
                    </li>
                  ))}
                </ul>

                <div className="mt-3 space-y-0.5 border-t border-stone-100 pt-2 text-xs text-stone-600">
                  <div className="flex justify-between">
                    <span>Subtotal</span>
                    <span>{formatMoneyMinor(ord.subtotal_minor, ord.currency)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span>Tax</span>
                    <span>{formatMoneyMinor(ord.tax_minor, ord.currency)}</span>
                  </div>
                  <div className="flex justify-between pt-1 text-sm font-bold text-stone-900">
                    <span>Total</span>
                    <span>{formatMoneyMinor(ord.total_minor, ord.currency)}</span>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
