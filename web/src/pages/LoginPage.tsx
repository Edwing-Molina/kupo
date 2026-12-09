import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, Mail, Phone, Store, Ticket, User } from 'lucide-react';
import { apiRequest, type AuthSession } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { homePathForRole, useAuth } from '../context/AuthContext';
import { buildE164Phone, PhoneInput } from '../components/PhoneInput';

export function LoginPage() {
  const [searchParams] = useSearchParams();
  const initialTab = searchParams.get('tab') === 'staff' ? 'staff' : 'customer';
  const registeredKind = searchParams.get('registered');

  const [mode, setMode] = useState<'customer' | 'staff'>(initialTab);
  const [customerMethod, setCustomerMethod] = useState<'phone' | 'email'>('phone');
  const [dialCode, setDialCode] = useState('+52');
  const [localPhone, setLocalPhone] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { setSession } = useAuth();
  const navigate = useNavigate();

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);

    let body: Record<string, string>;
    let endpoint: string;

    if (mode === 'staff') {
      endpoint = '/api/v1/auth/login/staff';
      body = { email, password };
    } else {
      endpoint = '/api/v1/auth/login/customer';
      const identifier = customerMethod === 'phone' ? buildE164Phone(dialCode, localPhone) : email.trim();
      if (!identifier) {
        setError('Ingresa tu teléfono o correo para continuar.');
        return;
      }
      body = { identifier, password };
    }

    setSubmitting(true);
    try {
      const res = await apiRequest<AuthSession>(endpoint, { method: 'POST', body, skipRefresh: true });
      setSession(res);
      navigate(homePathForRole(res.role), { replace: true });
    } catch (err) {
      setError(friendlyErrorMessage(err, 'No pudimos iniciar sesión. Verifica tus credenciales.'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen bg-gradient-to-br from-indigo-50 via-white to-emerald-50 px-4 py-8">
      <div className="mx-auto max-w-md">
        <Link
          to="/"
          className="mb-4 inline-flex min-h-[44px] items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-indigo-600"
        >
          <ArrowLeft className="h-4 w-4" />
          Volver al inicio
        </Link>

        <div className="rounded-3xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8">
          <div className="mb-6 flex flex-col items-center text-center">
            <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-indigo-600 text-white">
              <Ticket className="h-6 w-6" />
            </div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900">Inicia sesión en Kupo</h1>
            <p className="mt-1 text-sm text-slate-500">Elige tu perfil para entrar a tu cuenta</p>
          </div>

          {registeredKind && (
            <div className="mb-5 flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
              <span>
                {registeredKind === 'business'
                  ? '¡Negocio registrado con éxito! Inicia sesión con tu correo de Administrador.'
                  : '¡Tu tarjeta Kupo fue creada! Inicia sesión para ver tu código QR.'}
              </span>
            </div>
          )}

          {/* Selector de rol */}
          <div className="mb-5 grid grid-cols-2 gap-2 rounded-xl bg-slate-100 p-1">
            <button
              type="button"
              onClick={() => {
                setMode('customer');
                setError(null);
              }}
              className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg py-2 text-sm font-semibold transition-colors cursor-pointer ${
                mode === 'customer' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600 hover:text-slate-900'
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
              className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg py-2 text-sm font-semibold transition-colors cursor-pointer ${
                mode === 'staff' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              <Store className="h-4 w-4" />
              Negocio / Staff
            </button>
          </div>

          {error && (
            <div role="alert" className="mb-4 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            {mode === 'customer' ? (
              <div className="space-y-3">
                <div className="flex items-center justify-between text-xs font-medium text-slate-600">
                  <span>¿Cómo deseas ingresar?</span>
                  <div className="inline-flex gap-1 rounded-lg bg-slate-100 p-0.5">
                    <button
                      type="button"
                      onClick={() => setCustomerMethod('phone')}
                      className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 transition-colors cursor-pointer ${
                        customerMethod === 'phone' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600'
                      }`}
                    >
                      <Phone className="h-3.5 w-3.5" />
                      Teléfono
                    </button>
                    <button
                      type="button"
                      onClick={() => setCustomerMethod('email')}
                      className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 transition-colors cursor-pointer ${
                        customerMethod === 'email' ? 'bg-white text-indigo-700 shadow-xs' : 'text-slate-600'
                      }`}
                    >
                      <Mail className="h-3.5 w-3.5" />
                      Correo
                    </button>
                  </div>
                </div>

                {customerMethod === 'phone' ? (
                  <PhoneInput
                    label="Número de celular"
                    countryCode={dialCode}
                    localNumber={localPhone}
                    onCountryChange={setDialCode}
                    onLocalNumberChange={setLocalPhone}
                  />
                ) : (
                  <div>
                    <label htmlFor="login-cus-email" className="mb-1.5 block text-sm font-medium text-slate-700">
                      Correo electrónico
                    </label>
                    <input
                      id="login-cus-email"
                      type="email"
                      autoComplete="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="carlos@correo.com"
                      className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
                    />
                  </div>
                )}
              </div>
            ) : (
              <div>
                <label htmlFor="login-staff-email" className="mb-1.5 block text-sm font-medium text-slate-700">
                  Correo del negocio o recepción
                </label>
                <input
                  id="login-staff-email"
                  type="email"
                  autoComplete="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="admin@tunegocio.mx"
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
                />
              </div>
            )}

            <div>
              <label htmlFor="login-password" className="mb-1.5 block text-sm font-medium text-slate-700">
                Contraseña
              </label>
              <input
                id="login-password"
                type="password"
                autoComplete="current-password"
                required
                minLength={8}
                maxLength={128}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="min-h-[48px] w-full rounded-xl bg-indigo-600 py-3 text-sm font-semibold text-white transition-colors hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
            >
              {submitting ? 'Ingresando...' : 'Iniciar sesión'}
            </button>
          </form>

          <div className="mt-6 flex flex-col gap-2 border-t border-slate-100 pt-5 text-center text-sm text-slate-600">
            <Link to="/register/customer" className="font-semibold text-emerald-700 hover:underline">
              ¿Eres cliente nuevo? Crea tu tarjeta Kupo
            </Link>
            <Link to="/register/business" className="font-semibold text-indigo-700 hover:underline">
              ¿Tienes un negocio físico? Regístralo gratis
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
