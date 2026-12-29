import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';
import { ApiError, fetchStaffMe, staffLogin, staffLogout, type StaffIdentity } from './api';

interface AuthContextValue {
  staff: StaffIdentity | null;
  csrfToken: string | undefined;
  loading: boolean;
  login: (input: {
    restaurant_slug: string;
    phone_number: string;
    password: string;
  }) => Promise<StaffIdentity>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [staff, setStaff] = useState<StaffIdentity | null>(null);
  const [csrfToken, setCsrfToken] = useState<string | undefined>(undefined);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const controller = new AbortController();
    fetchStaffMe(controller.signal)
      .then((identity) => setStaff(identity))
      .catch((err) => {
        if (controller.signal.aborted) {
          return;
        }
        if (err instanceof ApiError && err.status === 401) {
          setStaff(null);
          return;
        }
        setStaff(null);
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => controller.abort();
  }, []);

  const login = useCallback(
    async (input: { restaurant_slug: string; phone_number: string; password: string }) => {
      const res = await staffLogin(input);
      setStaff(res.staff);
      setCsrfToken(res.csrf_token);
      return res.staff;
    },
    [],
  );

  const logout = useCallback(async () => {
    try {
      await staffLogout(csrfToken);
    } finally {
      setStaff(null);
      setCsrfToken(undefined);
    }
  }, [csrfToken]);

  return (
    <AuthContext.Provider value={{ staff, csrfToken, loading, login, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within AuthProvider.');
  }
  return ctx;
}
