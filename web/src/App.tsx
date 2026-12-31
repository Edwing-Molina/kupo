import { useEffect, useState, type ReactNode } from 'react';
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AuthProvider, homePathForRole, useAuth } from './context/AuthContext';
import { PWAInstallProvider } from './context/PWAInstallContext';
import type { Role } from './lib/api';
import {
  hasNonEmptyResetToken,
  resolveGuestRedirect,
  resolveResetPasswordRedirect,
  resolveWildcardRedirect,
} from './lib/routing';
import { Navbar } from './components/Navbar';
import { HomePage } from './pages/HomePage';
import { LoginPage } from './pages/LoginPage';
import { ForgotPasswordPage } from './pages/ForgotPasswordPage';
import { ResetPasswordPage } from './pages/ResetPasswordPage';
import { RegisterBusinessPage } from './pages/RegisterBusinessPage';
import { RegisterCustomerPage } from './pages/RegisterCustomerPage';
import { CustomerPortalPage } from './pages/CustomerPortalPage';
import { ReceptionPage } from './pages/ReceptionPage';
import { AdminPage } from './pages/AdminPage';

function FullscreenLoader() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 text-sm text-slate-500">
      Cargando Kupo...
    </div>
  );
}

function GuestOnly({ children }: { children: ReactNode }) {
  const { session, loading, loggingOut } = useAuth();
  if (loading || loggingOut) {
    return <FullscreenLoader />;
  }
  const target = resolveGuestRedirect(session?.role ?? null);
  if (target) {
    return <Navigate to={target} replace />;
  }
  return <>{children}</>;
}

function ResetPasswordGate() {
  const { session, loading, loggingOut } = useAuth();
  const location = useLocation();
  // Latchear token al montar y limpiar ?token= inmediatamente del historial sin esperar /auth/me (ADR 0006/0010).
  const [initialToken] = useState(() => new URLSearchParams(location.search).get('token')?.trim() ?? '');
  const [hadInitialToken] = useState(() => hasNonEmptyResetToken(location.search));

  useEffect(() => {
    if (window.location.search.includes('token=')) {
      window.history.replaceState({}, '', '/reset-password');
    }
  }, []);

  if (loading || loggingOut) {
    return <FullscreenLoader />;
  }
  const target = resolveResetPasswordRedirect(session?.role ?? null, hadInitialToken);
  if (target) {
    return <Navigate to={target} replace />;
  }
  return <ResetPasswordPage initialToken={initialToken} />;
}

function RequireRole({ allowed, children }: { allowed: Role[]; children: ReactNode }) {
  const { session, loading, loggingOut } = useAuth();
  if (loading || loggingOut) {
    return <FullscreenLoader />;
  }
  if (!session) {
    return <Navigate to="/login" replace />;
  }
  if (!allowed.includes(session.role)) {
    return <Navigate to={homePathForRole(session.role)} replace />;
  }
  return (
    <>
      <Navbar />
      {children}
    </>
  );
}

function WildcardRedirect() {
  const { session, loading, loggingOut } = useAuth();
  if (loading || loggingOut) {
    return <FullscreenLoader />;
  }
  return <Navigate to={resolveWildcardRedirect(session?.role ?? null)} replace />;
}

export function App() {
  return (
    <PWAInstallProvider>
      <AuthProvider>
        <BrowserRouter>
          <Routes>
            <Route
              path="/"
              element={
                <GuestOnly>
                  <HomePage />
                </GuestOnly>
              }
            />
            <Route
              path="/login"
              element={
                <GuestOnly>
                  <LoginPage />
                </GuestOnly>
              }
            />
            <Route
              path="/forgot-password"
              element={
                <GuestOnly>
                  <ForgotPasswordPage />
                </GuestOnly>
              }
            />
            <Route path="/reset-password" element={<ResetPasswordGate />} />
            <Route
              path="/register/business"
              element={
                <GuestOnly>
                  <RegisterBusinessPage />
                </GuestOnly>
              }
            />
            <Route
              path="/register/customer"
              element={
                <GuestOnly>
                  <RegisterCustomerPage />
                </GuestOnly>
              }
            />
            <Route
              path="/app/*"
              element={
                <RequireRole allowed={['CUSTOMER']}>
                  <CustomerPortalPage />
                </RequireRole>
              }
            />
            <Route
              path="/reception/*"
              element={
                <RequireRole allowed={['RECEPTION', 'ADMIN']}>
                  <ReceptionPage />
                </RequireRole>
              }
            />
            <Route
              path="/admin/*"
              element={
                <RequireRole allowed={['ADMIN']}>
                  <AdminPage />
                </RequireRole>
              }
            />
            <Route path="*" element={<WildcardRedirect />} />
          </Routes>
        </BrowserRouter>
      </AuthProvider>
    </PWAInstallProvider>
  );
}
