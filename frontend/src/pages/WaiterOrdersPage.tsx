import { useCallback, useEffect, useState } from 'react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  fetchStaffOrders,
  markOrderServed,
  staffCloseTableSession,
  type Order,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { formatMoneyMinor } from '../lib/money';
import { useRealtimeSync } from '../lib/realtime';

export function WaiterOrdersPage() {
  const { csrfToken } = useAuth();
  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async (signal?: AbortSignal) => {
    try {
      const list = await fetchStaffOrders(undefined, signal);
      setOrders(list);
      setError(null);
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

  const live = useRealtimeSync('/api/v1/staff/ws', () => {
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

  async function handleServe(orderId: string) {
    setError(null);
    setNotice(null);
    setBusyId(orderId);
    try {
      const updated = await markOrderServed(orderId, csrfToken);
      setOrders((prev) =>
        prev.map((o) => (o.order_id === updated.order_id ? { ...o, ...updated } : o)),
      );
      setNotice(`Order #${updated.order_number} marked served.`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to mark order served.');
    } finally {
      setBusyId(null);
    }
  }

  async function handleCloseSession(sessionId: string) {
    setError(null);
    setNotice(null);
    setBusyId(sessionId);
    try {
      await staffCloseTableSession(sessionId, csrfToken);
      setNotice('Table session closed.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to close table session.');
    } finally {
      setBusyId(null);
    }
  }

  const bySession = orders.reduce<Record<string, Order[]>>((acc, ord) => {
    acc[ord.table_session_id] = acc[ord.table_session_id] ?? [];
    acc[ord.table_session_id].push(ord);
    return acc;
  }, {});

  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-lg font-bold text-stone-900">Table Orders</h1>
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
      </Card>

      {error && (
        <div
          role="alert"
          className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800"
        >
          {error}
        </div>
      )}
      {notice && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          {notice}
        </div>
      )}

      {loading ? (
        <Card>
          <p className="text-sm text-stone-600">Loading table orders…</p>
        </Card>
      ) : Object.keys(bySession).length === 0 ? (
        <Card>
          <p className="text-sm text-stone-500">No orders yet.</p>
        </Card>
      ) : (
        Object.entries(bySession).map(([sessionId, sessionOrders]) => (
          <Card key={sessionId}>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-stone-100 pb-3">
              <div>
                <h2 className="text-base font-bold text-stone-900">
                  {sessionOrders[0]?.table_display_name ?? 'Table Session'}
                </h2>
                <p className="text-xs text-stone-500">{sessionOrders.length} order(s)</p>
              </div>
              <Button
                variant="secondary"
                className="px-3 py-1.5 text-xs"
                disabled={busyId === sessionId}
                onClick={() => void handleCloseSession(sessionId)}
              >
                Close Table
              </Button>
            </div>

            <ul className="mt-3 divide-y divide-stone-100">
              {sessionOrders.map((ord) => (
                <li
                  key={ord.order_id}
                  className="flex flex-wrap items-center justify-between gap-3 py-2.5"
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-semibold text-stone-900">
                        #{ord.order_number}
                      </span>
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
                    <p className="text-xs text-stone-500">
                      {ord.items.map((it) => `${it.quantity}× ${it.item_name}`).join(', ')} ·{' '}
                      {formatMoneyMinor(ord.total_minor, ord.currency)}
                    </p>
                  </div>
                  {ord.status === 'READY' && (
                    <Button
                      className="px-3 py-1.5 text-xs"
                      disabled={busyId === ord.order_id}
                      onClick={() => void handleServe(ord.order_id)}
                    >
                      Mark Served
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          </Card>
        ))
      )}
    </div>
  );
}
