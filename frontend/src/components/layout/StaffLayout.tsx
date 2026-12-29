import { Link, Navigate, useLocation } from 'react-router-dom';
import type { ReactNode } from 'react';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { StatusBadge } from '../ui/StatusBadge';
import { useAuth } from '../../lib/auth';
import type { StaffRole } from '../../lib/api';

interface RequireStaffProps {
  children: ReactNode;
  roles?: StaffRole[];
}

export function RequireStaff({ children, roles }: RequireStaffProps) {
  const { staff, loading } = useAuth();
  const location = useLocation();

  if (loading) {
    return (
      <Card>
        <p className="text-sm text-stone-600">Checking session…</p>
      </Card>
    );
  }

  if (!staff) {
    return <Navigate to="/staff/login" replace state={{ from: location.pathname }} />;
  }

  if (roles && !roles.includes(staff.role)) {
    return (
      <Card>
        <h1 className="text-lg font-semibold text-stone-900">Access denied</h1>
        <p className="mt-1 text-sm text-stone-600">
          Your role ({staff.role}) does not have permission to view this page.
        </p>
      </Card>
    );
  }

  return <>{children}</>;
}

export function StaffNav({ children }: { children: ReactNode }) {
  const { staff, logout } = useAuth();
  const location = useLocation();

  if (!staff) {
    return <>{children}</>;
  }

  const linkClass = (path: string) =>
    `rounded-lg px-3 py-1.5 text-sm font-medium transition ${
      location.pathname === path
        ? 'bg-amber-100 text-amber-900'
        : 'text-stone-600 hover:bg-stone-100 hover:text-stone-900'
    }`;

  return (
    <div className="space-y-5">
      <div className="print:hidden flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-stone-200 bg-white px-4 py-3 shadow-sm">
        <div className="flex flex-wrap items-center gap-2">
          <Link to="/staff/tables" className={linkClass('/staff/tables')}>
            Tables
          </Link>
          {(staff.role === 'WAITER' || staff.role === 'ADMIN') && (
            <Link to="/staff/orders" className={linkClass('/staff/orders')}>
              Orders
            </Link>
          )}
          {(staff.role === 'KITCHEN' || staff.role === 'ADMIN') && (
            <Link to="/staff/kitchen" className={linkClass('/staff/kitchen')}>
              Kitchen
            </Link>
          )}
          {staff.role === 'ADMIN' && (
            <>
              <Link to="/admin/menu" className={linkClass('/admin/menu')}>
                Menu
              </Link>
              <Link to="/admin/staff" className={linkClass('/admin/staff')}>
                Staff
              </Link>
            </>
          )}
        </div>

        <div className="flex items-center gap-2.5">
          <div className="text-right">
            <p className="text-xs font-semibold text-stone-900">{staff.name}</p>
            <p className="text-[11px] text-stone-500">{staff.restaurant_slug}</p>
          </div>
          <StatusBadge label={staff.role} tone="warning" />
          <Button variant="secondary" className="px-3 py-1.5 text-xs" onClick={() => void logout()}>
            Sign out
          </Button>
        </div>
      </div>

      {children}
    </div>
  );
}
