import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';
import { apiRequest, type AuthSession } from '../lib/api';
import { homePathForRole } from '../lib/routing';

export { homePathForRole };

interface AuthContextValue {
  session: AuthSession | null;
  loading: boolean;
  loggingOut: boolean;
  refreshMe: () => Promise<void>;
  setSession: (s: AuthSession | null) => void;
  logout: (onCleared?: () => void) => Promise<void>;
  clearSessionSilently: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<AuthSession | null>(null);
  const [loading, setLoading] = useState(true);
  const [loggingOut, setLoggingOut] = useState(false);

  const refreshMe = useCallback(async () => {
    try {
      const me = await apiRequest<AuthSession>('/api/v1/auth/me');
      setSession(me);
    } catch {
      setSession(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshMe();
  }, [refreshMe]);

  const logout = useCallback(async (onCleared?: () => void) => {
    setLoggingOut(true);
    try {
      await apiRequest('/api/v1/auth/logout', { method: 'POST', skipRefresh: true });
    } catch {
      // Aunque el servidor falle o la sesión ya expirara, limpiamos el estado local.
    } finally {
      setSession(null);
      onCleared?.();
      setLoggingOut(false);
    }
  }, []);

  const clearSessionSilently = useCallback(async () => {
    try {
      await apiRequest('/api/v1/auth/logout', { method: 'POST', skipRefresh: true });
    } catch {
      // Si la sesión ya expiró o falló la red, igualmente limpiamos el estado local.
    } finally {
      setSession(null);
    }
  }, []);

  return (
    <AuthContext.Provider
      value={{ session, loading, loggingOut, refreshMe, setSession, logout, clearSessionSilently }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider');
  }
  return ctx;
}
