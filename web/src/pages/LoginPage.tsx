import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Store, Ticket, User } from 'lucide-react';
import { ApiError, apiRequest, type AuthSession } from '../lib/api';
import { homePathForRole, useAuth } from '../context/AuthContext';

export function LoginPage() {
  const [mode, setMode] = useState<'customer' | 'staff'>('customer');
  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { setSession } = useAuth();
  const navigate = useNavigate();

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const endpoint = mode === 'staff' ? '/api/v1/auth/login/staff' : '/api/v1/auth/login/customer';
      const body = mode === 'staff' ? { email: identifier, password } : { identifier, password };
      const res = await apiRequest<AuthSession>(endpoint, { method: 'POST', body, skipRefresh: true });
      setSession(res);
      navigate(homePathForRole(res.role), { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'No se pudo iniciar sesión.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-gradient-to-br from-indigo-50 via-white to-emerald-50 px-4 py-12">
      <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-indigo-600 text-white">
            <Ticket className="h-6 w-6" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Bienvenido a Kupo</h1>
          <p className="mt-1 text-sm text-slate-500">Lealtad por sellos y cupones para negocios físicos</p>
        </div>

        <div className="mb-6 grid grid-cols-2 gap-2 rounded-xl bg-slate-100 p-1">
          <button
            type="button"
            onClick={() => {
              setMode('customer');
              setError(null);
            }}
            className={`flex items-center justify-center gap-1.5 rounded-lg py-2 text-sm font-medium transition cursor-pointer ${
              mode === 'customer' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600'
            }`}
          >
            <User className="h-4 w-4" />
            Cliente
          </button>
          <button
            type="button"
            onClick={() => {
              setMode('staff');
              setError(null);
            }}
            className={`flex items-center justify-center gap-1.5 rounded-lg py-2 text-sm font-medium transition cursor-pointer ${
              mode === 'staff' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600'
            }`}
          >
            <Store className="h-4 w-4" />
            Negocio / Staff
          </button>
        </div>

        {error && (
          <div className="mb-4 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="mb-1 block text-sm font-medium text-slate-700">
              {mode === 'staff' ? 'Correo electrónico' : 'Teléfono (+52...) o correo'}
            </label>
            <input
              type={mode === 'staff' ? 'email' : 'text'}
              required
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
              placeholder={mode === 'staff' ? 'admin@tunegocio.mx' : '+529991234567'}
              className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            />
          </div>

          <div>
            <label className="mb-1 block text-sm font-medium text-slate-700">Contraseña</label>
            <input
              type="password"
              required
              minLength={8}
              maxLength={128}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
              className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            />
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
          >
            {submitting ? 'Ingresando...' : 'Iniciar sesión'}
          </button>
        </form>

        <div className="mt-6 flex flex-col gap-2 border-t border-slate-100 pt-5 text-center text-sm text-slate-600">
          <Link to="/register/customer" className="font-medium text-indigo-600 hover:underline">
            ¿Eres cliente nuevo? Crea tu tarjeta Kupo
          </Link>
          <Link to="/register/business" className="font-medium text-slate-700 hover:underline">
            ¿Tienes un negocio físico? Regístralo gratis
          </Link>
        </div>
      </div>
    </div>
  );
}
