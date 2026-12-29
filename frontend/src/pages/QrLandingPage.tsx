import { useEffect, useState, type FormEvent } from 'react';
import { Link, useParams } from 'react-router-dom';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  customerLogout,
  customerRegister,
  customerSendOTP,
  customerVerifyOTP,
  fetchCurrentTableSession,
  fetchCustomerMe,
  guestActivateTable,
  lookupPublicQR,
  type CustomerProfile,
  type GuestSessionView,
  type OTPInitiatedResult,
  type PublicQRContext,
} from '../lib/api';

type Step = 'loading' | 'qr_error' | 'auth' | 'otp' | 'key' | 'joined';

export function QrLandingPage() {
  const { qrToken } = useParams<{ qrToken: string }>();

  const [step, setStep] = useState<Step>('loading');
  const [qrContext, setQrContext] = useState<PublicQRContext | null>(null);
  const [customer, setCustomer] = useState<CustomerProfile | null>(null);
  const [csrfToken, setCsrfToken] = useState<string | undefined>(undefined);
  const [session, setSession] = useState<GuestSessionView | null>(null);

  const [authMode, setAuthMode] = useState<'register' | 'login'>('register');
  const [name, setName] = useState('');
  const [phoneNumber, setPhoneNumber] = useState('');
  const [dob, setDob] = useState('');
  const [marketingConsent, setMarketingConsent] = useState(false);

  const [otpChallenge, setOtpChallenge] = useState<OTPInitiatedResult | null>(null);
  const [otpCode, setOtpCode] = useState('');
  const [activationKey, setActivationKey] = useState('');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!qrToken) {
      setError('This QR code is invalid or unavailable.');
      setStep('qr_error');
      return;
    }

    const controller = new AbortController();
    setStep('loading');
    setError(null);

    (async () => {
      try {
        const ctx = await lookupPublicQR(qrToken, controller.signal);
        setQrContext(ctx);

        try {
          const me = await fetchCustomerMe(controller.signal);
          setCustomer(me);
          const current = await fetchCurrentTableSession(controller.signal);
          if (current && current.table.id === ctx.table.id && current.status === 'ACTIVE') {
            setSession(current);
            setStep('joined');
          } else {
            setStep('key');
          }
        } catch {
          if (!controller.signal.aborted) {
            setStep('auth');
          }
        }
      } catch (err) {
        if (controller.signal.aborted) {
          return;
        }
        setError(
          err instanceof ApiError ? err.message : 'This QR code could not be verified right now.',
        );
        setStep('qr_error');
      }
    })();

    return () => controller.abort();
  }, [qrToken]);

  async function handleStartAuth(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const challenge =
        authMode === 'register'
          ? await customerRegister({
              name: name.trim(),
              phone_number: phoneNumber.trim(),
              date_of_birth: dob,
            })
          : await customerSendOTP({
              phone_number: phoneNumber.trim(),
              purpose: 'LOGIN',
            });
      setOtpChallenge(challenge);
      setOtpCode('');
      setStep('otp');
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Unable to send verification code.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function handleVerifyOTP(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!otpChallenge) {
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const res = await customerVerifyOTP({
        verification_id: otpChallenge.verification_id,
        otp: otpCode.trim(),
      });
      setCustomer(res.customer);
      setCsrfToken(res.csrf_token);
      setStep('key');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to verify code.');
    } finally {
      setSubmitting(false);
    }
  }

  async function handleJoinTable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!qrToken) {
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const joined = await guestActivateTable(
        { qr_token: qrToken, activation_key: activationKey.trim() },
        csrfToken,
      );
      setSession(joined);
      setActivationKey('');
      setStep('joined');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to activate table.');
    } finally {
      setSubmitting(false);
    }
  }

  async function handleSignOut() {
    try {
      await customerLogout(csrfToken);
    } finally {
      setCustomer(null);
      setSession(null);
      setCsrfToken(undefined);
      setStep('auth');
    }
  }

  if (step === 'loading') {
    return (
      <Card className="text-center">
        <p className="text-sm text-stone-600">Verifying table QR code…</p>
      </Card>
    );
  }

  if (step === 'qr_error') {
    return (
      <Card className="text-center">
        <StatusBadge label="Unavailable" tone="danger" />
        <h1 className="mt-3 text-xl font-bold text-stone-900">QR Code Unavailable</h1>
        <p className="mt-2 text-sm text-stone-600">{error}</p>
        <p className="mt-4 text-xs text-stone-500">
          Please ask a member of the restaurant team for assistance.
        </p>
      </Card>
    );
  }

  return (
    <div className="space-y-4">
      {qrContext && (
        <Card className="text-center">
          <StatusBadge label="Table verified" tone="success" />
          <h1 className="mt-2 text-xl font-bold text-stone-900">{qrContext.restaurant.name}</h1>
          <p className="text-sm font-semibold text-amber-700">{qrContext.table.display_name}</p>
        </Card>
      )}

      {error && (
        <div
          role="alert"
          className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800"
        >
          {error}
        </div>
      )}

      {step === 'auth' && (
        <Card>
          <div className="mb-4 flex gap-2">
            <button
              type="button"
              onClick={() => setAuthMode('register')}
              className={`flex-1 rounded-xl py-2 text-sm font-semibold ${
                authMode === 'register'
                  ? 'bg-amber-600 text-white'
                  : 'bg-stone-100 text-stone-700 hover:bg-stone-200'
              }`}
            >
              First-time guest
            </button>
            <button
              type="button"
              onClick={() => setAuthMode('login')}
              className={`flex-1 rounded-xl py-2 text-sm font-semibold ${
                authMode === 'login'
                  ? 'bg-amber-600 text-white'
                  : 'bg-stone-100 text-stone-700 hover:bg-stone-200'
              }`}
            >
              Returning guest
            </button>
          </div>

          <form className="space-y-3" onSubmit={(e) => void handleStartAuth(e)}>
            {authMode === 'register' && (
              <div>
                <label htmlFor="guest-name" className="block text-sm font-medium text-stone-700">
                  Full name
                </label>
                <input
                  id="guest-name"
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="mt-1 block w-full rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
                />
              </div>
            )}

            <div>
              <label htmlFor="guest-phone" className="block text-sm font-medium text-stone-700">
                Mobile number (with country code)
              </label>
              <input
                id="guest-phone"
                type="tel"
                required
                placeholder="+919876543210"
                value={phoneNumber}
                onChange={(e) => setPhoneNumber(e.target.value)}
                className="mt-1 block w-full rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
              />
            </div>

            {authMode === 'register' && (
              <>
                <div>
                  <label htmlFor="guest-dob" className="block text-sm font-medium text-stone-700">
                    Date of birth
                  </label>
                  <input
                    id="guest-dob"
                    type="date"
                    required
                    value={dob}
                    onChange={(e) => setDob(e.target.value)}
                    className="mt-1 block w-full rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
                  />
                  <p className="mt-1 text-xs text-stone-500">
                    Used only for your profile and optional birthday offers.
                  </p>
                </div>

                <label className="flex items-start gap-2.5 rounded-xl bg-stone-50 p-3 text-xs text-stone-600">
                  <input
                    type="checkbox"
                    checked={marketingConsent}
                    onChange={(e) => setMarketingConsent(e.target.checked)}
                    className="mt-0.5 rounded border-stone-300"
                  />
                  <span>
                    Optional: I agree to receive promotional messages and birthday offers from{' '}
                    {qrContext?.restaurant.name ?? 'this restaurant'}. I can opt out at any time.
                  </span>
                </label>
              </>
            )}

            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting ? 'Sending OTP…' : 'Send verification code'}
            </Button>
          </form>
        </Card>
      )}

      {step === 'otp' && otpChallenge && (
        <Card>
          <h2 className="text-lg font-bold text-stone-900">Enter verification code</h2>
          <p className="mt-1 text-sm text-stone-600">
            We sent a 6-digit code to {otpChallenge.masked_phone_number}.
          </p>

          <form className="mt-4 space-y-3" onSubmit={(e) => void handleVerifyOTP(e)}>
            <input
              type="text"
              inputMode="numeric"
              aria-label="Verification code"
              maxLength={6}
              required
              placeholder="123456"
              value={otpCode}
              onChange={(e) => setOtpCode(e.target.value)}
              className="block w-full rounded-xl border border-stone-300 px-3 py-2.5 text-center text-lg font-semibold tracking-widest focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
            />
            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting ? 'Verifying…' : 'Verify code'}
            </Button>
          </form>
        </Card>
      )}

      {step === 'key' && (
        <Card>
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-bold text-stone-900">Enter table activation key</h2>
              <p className="mt-1 text-sm text-stone-600">
                Welcome{customer ? `, ${customer.name}` : ''}! Ask your waiter for the 6-digit key
                for this table.
              </p>
            </div>
            <Button
              variant="secondary"
              className="px-3 py-1.5 text-xs"
              onClick={() => void handleSignOut()}
            >
              Sign out
            </Button>
          </div>

          <form className="mt-4 space-y-3" onSubmit={(e) => void handleJoinTable(e)}>
            <input
              type="text"
              inputMode="numeric"
              aria-label="Table activation key"
              maxLength={6}
              required
              placeholder="482193"
              value={activationKey}
              onChange={(e) => setActivationKey(e.target.value)}
              className="block w-full rounded-xl border border-stone-300 px-3 py-2.5 text-center text-lg font-semibold tracking-widest focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
            />
            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting ? 'Joining table…' : 'Join table'}
            </Button>
          </form>
        </Card>
      )}

      {step === 'joined' && session && (
        <Card className="text-center">
          <StatusBadge label="Session active" tone="success" />
          <h2 className="mt-3 text-xl font-bold text-stone-900">
            You&apos;re checked in at {session.table.display_name}
          </h2>
          <p className="mt-2 text-sm text-stone-600">Browse the menu and customize your dishes.</p>
          <div className="mt-4 flex flex-wrap justify-center gap-2">
            <Link
              to="/menu"
              className="inline-flex items-center justify-center rounded-xl bg-amber-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-amber-700"
            >
              Browse Menu
            </Link>
            <Button variant="secondary" onClick={() => void handleSignOut()}>
              Sign out
            </Button>
          </div>
        </Card>
      )}
    </div>
  );
}
