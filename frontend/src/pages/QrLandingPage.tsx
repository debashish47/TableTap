import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import { ApiError, lookupPublicQR, type PublicQRContext } from '../lib/api';

type LookupState =
  | { status: 'loading' }
  | { status: 'valid'; context: PublicQRContext }
  | { status: 'error'; message: string };

export function QrLandingPage() {
  const { qrToken } = useParams<{ qrToken: string }>();
  const [state, setState] = useState<LookupState>({ status: 'loading' });

  useEffect(() => {
    if (!qrToken) {
      setState({ status: 'error', message: 'This QR code is invalid or unavailable.' });
      return;
    }

    const controller = new AbortController();
    setState({ status: 'loading' });
    lookupPublicQR(qrToken, controller.signal)
      .then((context) => {
        setState({ status: 'valid', context });
      })
      .catch((err) => {
        if (controller.signal.aborted) {
          return;
        }
        setState({
          status: 'error',
          message:
            err instanceof ApiError ? err.message : 'This QR code could not be verified right now.',
        });
      });

    return () => controller.abort();
  }, [qrToken]);

  if (state.status === 'loading') {
    return (
      <Card className="text-center">
        <p className="text-sm text-stone-600">Verifying table QR code…</p>
      </Card>
    );
  }

  if (state.status === 'error') {
    return (
      <Card className="text-center">
        <StatusBadge label="Unavailable" tone="danger" />
        <h1 className="mt-3 text-xl font-bold text-stone-900">QR Code Unavailable</h1>
        <p className="mt-2 text-sm text-stone-600">{state.message}</p>
        <p className="mt-4 text-xs text-stone-500">
          Please ask a member of the restaurant team for assistance.
        </p>
      </Card>
    );
  }

  return (
    <Card className="text-center">
      <StatusBadge label="Table verified" tone="success" />
      <p className="mt-4 text-sm font-medium text-stone-500">Welcome to</p>
      <h1 className="mt-1 text-2xl font-bold text-stone-900">{state.context.restaurant.name}</h1>
      <p className="mt-2 text-lg font-semibold text-amber-700">
        {state.context.table.display_name}
      </p>
      <p className="mt-4 text-sm text-stone-600">
        Guest verification and table activation will be connected here in Phase 2.
      </p>
    </Card>
  );
}
