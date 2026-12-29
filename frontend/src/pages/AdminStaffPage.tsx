import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  createStaffUser,
  fetchStaffUsers,
  type StaffListItem,
  type StaffRole,
} from '../lib/api';
import { useAuth } from '../lib/auth';

export function AdminStaffPage() {
  const { csrfToken } = useAuth();
  const [users, setUsers] = useState<StaffListItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState('');
  const [phoneNumber, setPhoneNumber] = useState('');
  const [role, setRole] = useState<StaffRole>('WAITER');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const loadStaff = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const list = await fetchStaffUsers(signal);
      setUsers(list);
    } catch (err) {
      if (signal?.aborted) {
        return;
      }
      setError(err instanceof Error ? err.message : 'Unable to load staff accounts.');
    } finally {
      if (!signal?.aborted) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void loadStaff(controller.signal);
    return () => controller.abort();
  }, [loadStaff]);

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const created = await createStaffUser(
        {
          name: name.trim(),
          phone_number: phoneNumber.trim(),
          role,
          password,
        },
        csrfToken,
      );
      setUsers((prev) => [...prev, created]);
      setName('');
      setPhoneNumber('');
      setPassword('');
      setRole('WAITER');
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Unable to create staff account.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="space-y-5">
      <Card>
        <h1 className="text-lg font-bold text-stone-900">Add Staff Account</h1>
        <p className="mt-1 text-sm text-stone-600">
          Passwords must be at least 10 characters long and are hashed with Argon2id.
        </p>

        <form
          className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2"
          onSubmit={(e) => void handleCreate(e)}
        >
          <input
            type="text"
            aria-label="Full name"
            placeholder="Full name"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
          />
          <input
            type="tel"
            aria-label="Phone number"
            placeholder="+919876543210"
            required
            value={phoneNumber}
            onChange={(e) => setPhoneNumber(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
          />
          <select
            aria-label="Role"
            value={role}
            onChange={(e) => setRole(e.target.value as StaffRole)}
            className="rounded-xl border border-stone-300 bg-white px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
          >
            <option value="WAITER">Waiter</option>
            <option value="KITCHEN">Kitchen</option>
            <option value="ADMIN">Admin</option>
          </select>
          <input
            type="password"
            aria-label="Temporary password"
            placeholder="Password (min 10 chars)"
            required
            minLength={10}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none focus:ring-2 focus:ring-amber-600/20"
          />
          <div className="sm:col-span-2">
            <Button type="submit" disabled={submitting}>
              {submitting ? 'Adding…' : 'Add Staff Member'}
            </Button>
          </div>
        </form>
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-bold text-stone-900">Team Members</h2>
          <StatusBadge label={`${users.length} staff`} tone="neutral" />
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
          <p className="mt-4 text-sm text-stone-600">Loading team…</p>
        ) : users.length === 0 ? (
          <p className="mt-4 text-sm text-stone-500">No staff accounts found.</p>
        ) : (
          <ul className="mt-4 divide-y divide-stone-100">
            {users.map((u) => (
              <li
                key={u.id}
                className="flex items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div>
                  <p className="text-sm font-semibold text-stone-900">{u.name}</p>
                  <p className="text-xs text-stone-500">{u.masked_phone}</p>
                </div>
                <div className="flex items-center gap-2">
                  <StatusBadge label={u.role} tone="warning" />
                  <StatusBadge
                    label={u.is_active ? 'Active' : 'Inactive'}
                    tone={u.is_active ? 'success' : 'danger'}
                  />
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
