import { useCallback, useEffect, useState } from 'react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import { ApiError, fetchStaffOrders, updateStaffOrderStatus, type Order } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useRealtimeSync } from '../lib/realtime';

const FILTER_STATUSES = ['ALL', 'PLACED', 'ACCEPTED', 'PREPARING', 'READY'] as const;

export function KitchenPage() {
  const { csrfToken } = useAuth();
  const [orders, setOrders] = useState<Order[]>([]);
  const [filter, setFilter] = useState<string>('ALL');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rejectingId, setRejectingId] = useState<string | null>(null);
  const [rejectReason, setRejectReason] = useState('');

  const load = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const list = await fetchStaffOrders(
          filter === 'ALL' ? undefined : { status: filter },
          signal,
        );
        setOrders(list);
        setError(null);
      } catch (err) {
        if (!signal?.aborted) {
          setError(err instanceof ApiError ? err.message : 'Unable to load kitchen queue.');
        }
      } finally {
        if (!signal?.aborted) {
          setLoading(false);
        }
      }
    },
    [filter],
  );

  const live = useRealtimeSync('/api/v1/staff/ws', () => {
    void load();
  });

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    // Keep polling as a reliable fallback if WebSockets drop or are unavailable.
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

  async function transition(orderId: string, status: string, reason?: string) {
    setError(null);
    setBusyId(orderId);
    try {
      const updated = await updateStaffOrderStatus(orderId, status, reason, csrfToken);
      setOrders((prev) =>
        prev.map((o) => (o.order_id === updated.order_id ? { ...o, ...updated } : o)),
      );
      setRejectingId(null);
      setRejectReason('');
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Unable to update order status.',
      );
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-4">
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-bold text-stone-900">Kitchen Queue</h1>
              <StatusBadge label={live ? 'Live' : 'Polling'} tone={live ? 'success' : 'neutral'} />
            </div>
            <p className="text-xs text-stone-500">
              {live
                ? 'Connected for real-time updates (REST sync fallback active).'
                : 'Auto-refreshes every 5 seconds.'}
            </p>
          </div>
          <Button variant="secondary" className="px-3 py-1.5 text-xs" onClick={() => void load()}>
            Refresh
          </Button>
        </div>

        <div className="mt-3 flex flex-wrap gap-2">
          {FILTER_STATUSES.map((st) => (
            <button
              key={st}
              type="button"
              onClick={() => setFilter(st)}
              className={`rounded-full px-3 py-1 text-xs font-semibold ${
                filter === st
                  ? 'bg-amber-600 text-white'
                  : 'bg-stone-100 text-stone-700 hover:bg-stone-200'
              }`}
            >
              {st === 'ALL' ? 'All' : st}
            </button>
          ))}
        </div>
      </Card>

      {error && (
        <div
          role="alert"
          className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800"
        >
          {error}
        </div>
      )}

      {loading ? (
        <Card>
          <p className="text-sm text-stone-600">Loading kitchen orders…</p>
        </Card>
      ) : orders.length === 0 ? (
        <Card>
          <p className="text-sm text-stone-500">No orders in queue.</p>
        </Card>
      ) : (
        orders.map((ord) => (
          <Card key={ord.order_id}>
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <p className="text-base font-bold text-stone-900">
                  Order #{ord.order_number} · {ord.table_display_name ?? 'Table'}
                </p>
                <p className="text-xs text-stone-500">
                  Placed at {new Date(ord.created_at).toLocaleTimeString()}
                </p>
              </div>
              <StatusBadge
                label={ord.status}
                tone={
                  ord.status === 'READY' || ord.status === 'SERVED'
                    ? 'success'
                    : ord.status === 'REJECTED'
                      ? 'danger'
                      : 'warning'
                }
              />
            </div>

            {ord.special_instructions && (
              <p className="mt-2 rounded-lg bg-amber-50 px-3 py-1.5 text-xs font-medium text-amber-900">
                Order note: {ord.special_instructions}
              </p>
            )}

            <ul className="mt-3 divide-y divide-stone-100 text-sm">
              {ord.items.map((it) => (
                <li key={it.id} className="py-1.5">
                  <span className="font-semibold text-stone-900">
                    {it.quantity}× {it.item_name}
                  </span>
                  {it.options.length > 0 && (
                    <p className="text-xs text-stone-500">
                      {it.options.map((o) => o.option_name).join(', ')}
                    </p>
                  )}
                  {it.special_instructions && (
                    <p className="text-xs italic text-amber-800">{it.special_instructions}</p>
                  )}
                </li>
              ))}
            </ul>

            <div className="mt-3 flex flex-wrap gap-2 border-t border-stone-100 pt-3">
              {ord.status === 'PLACED' && (
                <>
                  <Button
                    disabled={busyId === ord.order_id}
                    onClick={() => void transition(ord.order_id, 'ACCEPTED')}
                  >
                    Accept
                  </Button>
                  <Button
                    variant="secondary"
                    disabled={busyId === ord.order_id}
                    onClick={() => {
                      setRejectingId(ord.order_id);
                      setRejectReason('');
                    }}
                  >
                    Reject
                  </Button>
                </>
              )}
              {ord.status === 'ACCEPTED' && (
                <Button
                  disabled={busyId === ord.order_id}
                  onClick={() => void transition(ord.order_id, 'PREPARING')}
                >
                  Start Preparing
                </Button>
              )}
              {ord.status === 'PREPARING' && (
                <Button
                  disabled={busyId === ord.order_id}
                  onClick={() => void transition(ord.order_id, 'READY')}
                >
                  Mark Ready
                </Button>
              )}
            </div>

            {rejectingId === ord.order_id && (
              <div className="mt-3 flex flex-wrap gap-2">
                <input
                  type="text"
                  placeholder="Rejection reason (required)"
                  value={rejectReason}
                  onChange={(e) => setRejectReason(e.target.value)}
                  className="flex-1 rounded-xl border border-stone-300 px-3 py-1.5 text-sm"
                />
                <Button
                  disabled={!rejectReason.trim() || busyId === ord.order_id}
                  onClick={() => void transition(ord.order_id, 'REJECTED', rejectReason.trim())}
                >
                  Confirm Reject
                </Button>
              </div>
            )}
          </Card>
        ))
      )}
    </div>
  );
}
