import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  createTable,
  fetchTables,
  regenerateTableQR,
  staffActivateTable,
  staffCloseTableSession,
  updateTable,
  type DiningTable,
  type QRGeneratedResult,
  type StaffActivateResult,
} from '../lib/api';
import { useAuth } from '../lib/auth';

export function TablesPage() {
  const { staff, csrfToken } = useAuth();
  const isAdmin = staff?.role === 'ADMIN';
  const canOperateTables = staff?.role === 'ADMIN' || staff?.role === 'WAITER';

  const [tables, setTables] = useState<DiningTable[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [tableNumber, setTableNumber] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const [revealedQR, setRevealedQR] = useState<QRGeneratedResult | null>(null);
  const [copiedQR, setCopiedQR] = useState(false);
  const [activatedKey, setActivatedKey] = useState<{
    tableName: string;
    result: StaffActivateResult;
  } | null>(null);
  const [busyTableId, setBusyTableId] = useState<string | null>(null);

  const loadTables = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const list = await fetchTables(signal);
      setTables(list);
    } catch (err) {
      if (signal?.aborted) {
        return;
      }
      setError(err instanceof Error ? err.message : 'Unable to load tables.');
    } finally {
      if (!signal?.aborted) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void loadTables(controller.signal);
    return () => controller.abort();
  }, [loadTables]);

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const res = await createTable(
        {
          table_number: tableNumber.trim(),
          ...(displayName.trim() ? { display_name: displayName.trim() } : {}),
        },
        csrfToken,
      );
      setTables((prev) => [...prev, res.table]);
      setCopiedQR(false);
      setRevealedQR(res);
      setTableNumber('');
      setDisplayName('');
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Unable to create table.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function handleToggleActive(table: DiningTable) {
    setError(null);
    setBusyTableId(table.id);
    try {
      const updated = await updateTable(table.id, { is_active: !table.is_active }, csrfToken);
      setTables((prev) => prev.map((t) => (t.id === updated.id ? updated : t)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to update table.');
    } finally {
      setBusyTableId(null);
    }
  }

  async function handleRegenerateQR(table: DiningTable) {
    setError(null);
    setBusyTableId(table.id);
    try {
      const res = await regenerateTableQR(table.id, csrfToken);
      setTables((prev) => prev.map((t) => (t.id === res.table.id ? res.table : t)));
      setCopiedQR(false);
      setRevealedQR(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to regenerate QR code.');
    } finally {
      setBusyTableId(null);
    }
  }

  async function handleActivateTable(table: DiningTable) {
    setError(null);
    setBusyTableId(table.id);
    try {
      const res = await staffActivateTable(table.id, csrfToken);
      setActivatedKey({ tableName: table.display_name, result: res });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to activate table.');
    } finally {
      setBusyTableId(null);
    }
  }

  async function handleCloseSession(sessionId: string) {
    setError(null);
    setBusyTableId(sessionId);
    try {
      await staffCloseTableSession(sessionId, csrfToken);
      setActivatedKey(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to close table session.');
    } finally {
      setBusyTableId(null);
    }
  }

  const qrUrl = revealedQR
    ? `${window.location.origin}/q/${encodeURIComponent(revealedQR.qr_token)}`
    : '';

  return (
    <div className="space-y-5">
      {activatedKey && (
        <Card className="border-emerald-300 bg-emerald-50/50 print:hidden">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-bold text-stone-900">
                Activation Key — {activatedKey.tableName}
              </h2>
              <p className="mt-1 text-xs text-stone-600">
                Share this single-use key with the guest. Shown once and expires at{' '}
                {new Date(activatedKey.result.expires_at).toLocaleTimeString()}.
              </p>
            </div>
            <div className="flex gap-2">
              <Button
                variant="secondary"
                className="px-3 py-1.5 text-xs"
                disabled={busyTableId === activatedKey.result.table_session_id}
                onClick={() => void handleCloseSession(activatedKey.result.table_session_id)}
              >
                Close session
              </Button>
              <Button
                variant="secondary"
                className="px-3 py-1.5 text-xs"
                onClick={() => setActivatedKey(null)}
              >
                Dismiss
              </Button>
            </div>
          </div>
          <p className="mt-4 rounded-xl bg-white px-4 py-3 text-center text-3xl font-bold tracking-[0.35em] text-stone-900 shadow-inner">
            {activatedKey.result.activation_key}
          </p>
        </Card>
      )}

      {revealedQR && (
        <Card className="border-amber-300 bg-amber-50/40">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-bold text-stone-900">
                QR Code — {revealedQR.table.display_name}
              </h2>
              <p className="mt-1 text-xs text-stone-600 print:hidden">
                Save or print this QR now. For security, the raw QR token is only shown once after
                creation or regeneration.
              </p>
            </div>
            <div className="flex gap-2 print:hidden">
              <Button variant="primary" onClick={() => window.print()}>
                Print QR
              </Button>
              <Button variant="secondary" onClick={() => setRevealedQR(null)}>
                Close
              </Button>
            </div>
          </div>

          <div className="mt-5 flex flex-col items-center rounded-2xl border border-stone-200 bg-white p-6 text-center">
            <p className="text-sm font-medium text-stone-500">{staff?.restaurant_slug}</p>
            <p className="mb-4 text-2xl font-bold text-stone-900">
              {revealedQR.table.display_name}
            </p>
            <QRCodeSVG value={qrUrl} size={220} level="M" includeMargin />
            <p className="mt-4 text-xs text-stone-500">Scan to view menu &amp; place your order</p>
          </div>

          <div className="mt-4 rounded-xl border border-amber-200 bg-white p-3 print:hidden">
            <p className="text-xs font-medium text-stone-600">
              Guest page link (for local testing)
            </p>
            <p className="mt-1 break-all font-mono text-xs text-stone-800">{qrUrl}</p>
            <div className="mt-3 flex flex-wrap gap-2">
              <a
                href={qrUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center justify-center rounded-xl bg-amber-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-amber-700"
              >
                Open Guest Page
              </a>
              <Button
                variant="secondary"
                className="px-3 py-1.5 text-xs"
                onClick={() => {
                  void navigator.clipboard?.writeText(qrUrl).then(() => setCopiedQR(true));
                }}
              >
                {copiedQR ? 'Copied!' : 'Copy Link'}
              </Button>
            </div>
          </div>
        </Card>
      )}

      {isAdmin && (
        <Card className="print:hidden">
          <h1 className="text-lg font-bold text-stone-900">Add Dining Table</h1>
          <p className="mt-1 text-sm text-stone-600">
            Creating a table generates a unique, unguessable QR token.
          </p>

          <form
            className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3"
            onSubmit={(e) => void handleCreate(e)}
          >
            <input
              type="text"
              aria-label="Table number"
              placeholder="Number (e.g. 12)"
              required
              value={tableNumber}
              onChange={(e) => setTableNumber(e.target.value)}
              className="rounded-xl border border-stone-300 px-3 py-2 text-sm text-stone-900 focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
            />
            <input
              type="text"
              aria-label="Display name"
              placeholder="Display name (optional)"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              className="rounded-xl border border-stone-300 px-3 py-2 text-sm text-stone-900 focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
            />
            <Button type="submit" disabled={submitting}>
              {submitting ? 'Creating…' : 'Create Table'}
            </Button>
          </form>
        </Card>
      )}

      <Card className="print:hidden">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-lg font-bold text-stone-900">Dining Tables</h2>
          <StatusBadge label={`${tables.length} total`} tone="neutral" />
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
          <p className="mt-4 text-sm text-stone-600">Loading tables…</p>
        ) : tables.length === 0 ? (
          <p className="mt-4 text-sm text-stone-500">No dining tables created yet.</p>
        ) : (
          <ul className="mt-4 divide-y divide-stone-100">
            {tables.map((table) => (
              <li
                key={table.id}
                className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div>
                  <div className="flex items-center gap-2">
                    <p className="text-sm font-semibold text-stone-900">{table.display_name}</p>
                    <StatusBadge
                      label={table.is_active ? 'Active' : 'Disabled'}
                      tone={table.is_active ? 'success' : 'danger'}
                    />
                  </div>
                  <p className="text-xs text-stone-500">Table #{table.table_number}</p>
                </div>

                {(canOperateTables || isAdmin) && (
                  <div className="flex flex-wrap gap-2">
                    {canOperateTables && table.is_active && (
                      <Button
                        variant="primary"
                        className="px-3 py-1.5 text-xs"
                        disabled={busyTableId === table.id}
                        onClick={() => void handleActivateTable(table)}
                      >
                        Issue Key
                      </Button>
                    )}
                    {isAdmin && (
                      <>
                        <Button
                          variant="secondary"
                          className="px-3 py-1.5 text-xs"
                          disabled={busyTableId === table.id}
                          onClick={() => void handleRegenerateQR(table)}
                        >
                          Regenerate QR
                        </Button>
                        <Button
                          variant="secondary"
                          className="px-3 py-1.5 text-xs"
                          disabled={busyTableId === table.id}
                          onClick={() => void handleToggleActive(table)}
                        >
                          {table.is_active ? 'Disable' : 'Enable'}
                        </Button>
                      </>
                    )}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
