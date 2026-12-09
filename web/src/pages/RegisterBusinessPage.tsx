import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowLeft, ChevronDown, Clock, Store } from 'lucide-react';
import { apiRequest } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';

const detectedTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'America/Merida';

const FRIENDLY_TIMEZONES = [
  { value: 'America/Merida', label: 'Mérida / Yucatán (Hora del Centro)' },
  { value: 'America/Mexico_City', label: 'Ciudad de México / Centro de México' },
  { value: 'America/Cancun', label: 'Cancún / Quintana Roo (Hora del Sureste)' },
  { value: 'America/Monterrey', label: 'Monterrey / Noreste de México' },
  { value: 'America/Mazatlan', label: 'Mazatlán / Pacífico' },
  { value: 'America/Tijuana', label: 'Tijuana / Baja California' },
  { value: 'America/Bogota', label: 'Bogotá / Colombia' },
  { value: 'America/Lima', label: 'Lima / Perú' },
  { value: 'America/Santiago', label: 'Santiago / Chile' },
  { value: 'America/Argentina/Buenos_Aires', label: 'Buenos Aires / Argentina' },
  { value: 'America/Guatemala', label: 'Ciudad de Guatemala' },
  { value: 'America/Costa_Rica', label: 'San José / Costa Rica' },
  { value: 'America/New_York', label: 'Nueva York / Este EE. UU.' },
  { value: 'America/Los_Angeles', label: 'Los Ángeles / Pacífico EE. UU.' },
  { value: 'Europe/Madrid', label: 'Madrid / España' },
];

const CURRENCY_OPTIONS = [
  { code: 'MXN', label: 'MXN — Peso mexicano ($)' },
  { code: 'USD', label: 'USD — Dólar estadounidense ($)' },
  { code: 'COP', label: 'COP — Peso colombiano ($)' },
  { code: 'ARS', label: 'ARS — Peso argentino ($)' },
  { code: 'CLP', label: 'CLP — Peso chileno ($)' },
  { code: 'PEN', label: 'PEN — Sol peruano (S/)' },
  { code: 'EUR', label: 'EUR — Euro (€)' },
];

export function RegisterBusinessPage() {
  const [businessName, setBusinessName] = useState('');
  const [currency, setCurrency] = useState('MXN');
  const [timezone, setTimezone] = useState(detectedTimezone);
  const [showTimezonePicker, setShowTimezonePicker] = useState(false);
  const [adminName, setAdminName] = useState('');
  const [adminEmail, setAdminEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const navigate = useNavigate();

  const timezoneOptions = FRIENDLY_TIMEZONES.some((t) => t.value === detectedTimezone)
    ? FRIENDLY_TIMEZONES
    : [{ value: detectedTimezone, label: `Detectada automáticamente (${detectedTimezone})` }, ...FRIENDLY_TIMEZONES];

  const friendlyCurrentTz =
    timezoneOptions.find((t) => t.value === timezone)?.label ?? timezone;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await apiRequest('/api/v1/auth/register/business', {
        method: 'POST',
        skipRefresh: true,
        body: {
          business_name: businessName,
          currency: currency.toUpperCase(),
          timezone,
          admin_name: adminName,
          admin_email: adminEmail,
          password,
        },
      });
      navigate('/login?tab=staff&registered=business', { replace: true });
    } catch (err) {
      setError(friendlyErrorMessage(err, 'No pudimos registrar tu negocio. Revisa los campos e intenta de nuevo.'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen bg-slate-50 px-4 py-8">
      <div className="mx-auto max-w-lg">
        <Link
          to="/"
          className="mb-4 inline-flex min-h-[44px] items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-indigo-600"
        >
          <ArrowLeft className="h-4 w-4" />
          Volver al inicio
        </Link>

        <div className="rounded-3xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
          <div className="mb-6 flex items-center gap-3">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-indigo-600 text-white">
              <Store className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-slate-900">Registra tu negocio en Kupo</h1>
              <p className="text-sm text-slate-500">En menos de un minuto tendrás tu panel de sellos y cupones</p>
            </div>
          </div>

          {error && (
            <div role="alert" className="mb-5 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label htmlFor="biz-name" className="mb-1.5 block text-sm font-medium text-slate-700">
                Nombre de tu negocio
              </label>
              <input
                id="biz-name"
                required
                maxLength={120}
                value={businessName}
                onChange={(e) => setBusinessName(e.target.value)}
                placeholder="Ej. Café Montejo"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <div>
              <label htmlFor="biz-currency" className="mb-1.5 block text-sm font-medium text-slate-700">
                Moneda principal
              </label>
              <select
                id="biz-currency"
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
                className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-sm cursor-pointer"
              >
                {CURRENCY_OPTIONS.map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="admin-name" className="mb-1.5 block text-sm font-medium text-slate-700">
                Tu nombre (Administrador)
              </label>
              <input
                id="admin-name"
                required
                value={adminName}
                onChange={(e) => setAdminName(e.target.value)}
                placeholder="Ej. Edwing Molina"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <div>
              <label htmlFor="admin-email" className="mb-1.5 block text-sm font-medium text-slate-700">
                Correo electrónico
              </label>
              <input
                id="admin-email"
                type="email"
                autoComplete="email"
                required
                value={adminEmail}
                onChange={(e) => setAdminEmail(e.target.value)}
                placeholder="admin@tunegocio.mx"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <div>
              <label htmlFor="admin-password" className="mb-1.5 block text-sm font-medium text-slate-700">
                Contraseña
              </label>
              <input
                id="admin-password"
                type="password"
                autoComplete="new-password"
                required
                minLength={8}
                maxLength={128}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Mínimo 8 caracteres"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
              <p className="mt-1 text-xs text-slate-500">Usa al menos 8 caracteres para proteger tu panel.</p>
            </div>

            {/* Zona horaria automática con divulgación progresiva (sin confundir al usuario) */}
            <div className="rounded-xl border border-slate-200 bg-slate-50/80 px-3.5 py-2.5">
              <button
                type="button"
                onClick={() => setShowTimezonePicker((v) => !v)}
                className="flex w-full items-center justify-between text-left text-xs text-slate-600 cursor-pointer"
              >
                <span className="flex items-center gap-1.5">
                  <Clock className="h-3.5 w-3.5 text-slate-400" />
                  <span>
                    Horario local detectado: <strong className="text-slate-800">{friendlyCurrentTz}</strong>
                  </span>
                </span>
                <span className="inline-flex items-center gap-0.5 font-semibold text-indigo-600">
                  Cambiar
                  <ChevronDown className={`h-3.5 w-3.5 transition-transform ${showTimezonePicker ? 'rotate-180' : ''}`} />
                </span>
              </button>

              {showTimezonePicker && (
                <div className="mt-3 space-y-1.5 border-t border-slate-200 pt-3">
                  <label htmlFor="biz-tz" className="block text-xs font-medium text-slate-700">
                    Ciudad / Horario de tu sucursal (usado para el límite diario de sellos)
                  </label>
                  <select
                    id="biz-tz"
                    value={timezone}
                    onChange={(e) => setTimezone(e.target.value)}
                    className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm cursor-pointer"
                  >
                    {timezoneOptions.map((tz) => (
                      <option key={tz.value} value={tz.value}>
                        {tz.label}
                      </option>
                    ))}
                  </select>
                </div>
              )}
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="min-h-[48px] w-full rounded-xl bg-indigo-600 py-3 text-sm font-semibold text-white transition-colors hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
            >
              {submitting ? 'Creando tu negocio...' : 'Crear negocio y cuenta Admin'}
            </button>
          </form>

          <p className="mt-6 text-center text-sm text-slate-600">
            ¿Ya tienes una cuenta de negocio?{' '}
            <Link to="/login?tab=staff" className="font-semibold text-indigo-600 hover:underline">
              Inicia sesión
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
