import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';

interface AppShellProps {
  children: ReactNode;
}

export function AppShell({ children }: AppShellProps) {
  return (
    <div className="flex min-h-screen flex-col bg-stone-50 text-stone-900">
      <header className="border-b border-stone-200 bg-white print:hidden">
        <div className="mx-auto flex max-w-2xl items-center justify-between px-4 py-3.5">
          <Link to="/" className="text-lg font-bold tracking-tight text-stone-900">
            Table<span className="text-amber-600">Tap</span>
          </Link>
          <Link
            to="/staff/login"
            className="text-xs font-medium text-stone-600 hover:text-amber-700"
          >
            Staff portal
          </Link>
        </div>
      </header>

      <main className="mx-auto w-full max-w-2xl flex-1 px-4 py-6">{children}</main>

      <footer className="border-t border-stone-200 bg-white print:hidden">
        <div className="mx-auto max-w-2xl px-4 py-3 text-center text-xs text-stone-500">
          QR-based restaurant ordering and table management
        </div>
      </footer>
    </div>
  );
}
