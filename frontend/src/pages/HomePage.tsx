import { useCallback, useEffect, useState } from 'react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import { fetchBackendReadiness } from '../lib/api';

type HealthState =
  { status: 'loading' } | { status: 'ready' } | { status: 'error'; message: string };

const UPCOMING_SURFACES = [
  { name: 'Staff & Admin Portal', phase: 'Phase 1', detail: 'Login, tables, and QR generation' },
  {
    name: 'Guest QR & Table Admission',
    phase: 'Phase 2',
    detail: 'OTP verification and activation key',
  },
  {
    name: 'Menu & Customization',
    phase: 'Phase 3',
    detail: 'Categories, items, and option groups',
  },
  { name: 'Cart & Orders', phase: 'Phase 4', detail: 'Server-priced, idempotent order placement' },
  {
    name: 'Waiter & Kitchen Queues',
    phase: 'Phase 5',
    detail: 'Order lifecycle and table closure',
  },
];

export function HomePage() {
  const [health, setHealth] = useState<HealthState>({ status: 'loading' });

  const checkHealth = useCallback(async (signal?: AbortSignal) => {
    setHealth({ status: 'loading' });
    try {
      const result = await fetchBackendReadiness(signal);
      if (result.status === 'ready') {
        setHealth({ status: 'ready' });
      } else {
        setHealth({ status: 'error', message: 'Backend reported an unexpected status.' });
      }
    } catch (err) {
      if (signal?.aborted) {
        return;
      }
      setHealth({
        status: 'error',
        message: err instanceof Error ? err.message : 'Unable to reach backend service.',
      });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void checkHealth(controller.signal);
    return () => controller.abort();
  }, [checkHealth]);

  return (
    <div className="space-y-5">
      <Card>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h1 className="text-xl font-bold tracking-tight text-stone-900">System Readiness</h1>
            <p className="mt-1 text-sm text-stone-600">
              Minimal frontend-to-backend health check via <code>GET /health/ready</code>.
            </p>
          </div>
          {health.status === 'loading' && <StatusBadge label="Checking..." tone="warning" />}
          {health.status === 'ready' && <StatusBadge label="Ready" tone="success" />}
          {health.status === 'error' && <StatusBadge label="Unavailable" tone="danger" />}
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl bg-stone-50 px-4 py-3 text-sm">
          <span className="text-stone-700">
            {health.status === 'loading' &&
              'Contacting backend and verifying database connectivity…'}
            {health.status === 'ready' && 'Backend API and PostgreSQL are healthy.'}
            {health.status === 'error' && health.message}
          </span>
          <Button
            variant="secondary"
            onClick={() => void checkHealth()}
            disabled={health.status === 'loading'}
          >
            Recheck
          </Button>
        </div>
      </Card>

      <Card>
        <h2 className="text-base font-semibold text-stone-900">Incremental Build Roadmap</h2>
        <p className="mt-1 text-sm text-stone-600">
          Upcoming modules will be enabled phase by phase once their APIs and security gates pass.
        </p>
        <ul className="mt-4 divide-y divide-stone-100">
          {UPCOMING_SURFACES.map((item) => (
            <li
              key={item.name}
              className="flex items-start justify-between gap-3 py-3 first:pt-0 last:pb-0"
            >
              <div>
                <p className="text-sm font-medium text-stone-900">{item.name}</p>
                <p className="text-xs text-stone-500">{item.detail}</p>
              </div>
              <StatusBadge label={item.phase} tone="neutral" />
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}
