import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, homePathForRole, useAuth } from './context/AuthContext';
import type { Role } from './lib/api';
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
import type { ReactNode } from 'react';

function RequireRole({ allowed, children }: { allowed: Role[]; children: ReactNode }) {
  const { session, loading } = useAuth();
  if (loading) {
    return <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">Cargando Kupo...</div>;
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

export function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/forgot-password" element={<ForgotPasswordPage />} />
          <Route path="/reset-password" element={<ResetPasswordPage />} />
          <Route path="/register/business" element={<RegisterBusinessPage />} />
          <Route path="/register/customer" element={<RegisterCustomerPage />} />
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
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
