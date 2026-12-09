import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowLeft, QrCode } from 'lucide-react';
import { apiRequest } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { buildE164Phone, PhoneInput } from '../components/PhoneInput';

export function RegisterCustomerPage() {
  const [name, setName] = useState('');
  const [dialCode, setDialCode] = useState('+52');
  const [localPhone, setLocalPhone] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const navigate = useNavigate();

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const fullPhone = buildE164Phone(dialCode, localPhone);
    if (!fullPhone || localPhone.replace(/\D/g, '').length < 7) {
      setError('Ingresa un número de teléfono válido (sin incluir la lada).');
      return;
    }

    setSubmitting(true);
    try {
      await apiRequest('/api/v1/auth/register/customer', {
        method: 'POST',
        skipRefresh: true,
        body: { name, phone: fullPhone, email, password },
      });
      navigate('/login?tab=customer&registered=customer', { replace: true });
    } catch (err) {
      setError(friendlyErrorMessage(err, 'No pudimos crear tu cuenta. Revisa tus datos e intenta de nuevo.'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen bg-slate-50 px-4 py-8">
      <div className="mx-auto max-w-md">
        <Link
          to="/"
          className="mb-4 inline-flex min-h-[44px] items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-indigo-600"
        >
          <ArrowLeft className="h-4 w-4" />
          Volver al inicio
        </Link>

        <div className="rounded-3xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
          <div className="mb-6 flex items-center gap-3">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-emerald-600 text-white">
              <QrCode className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-slate-900">Crea tu tarjeta Kupo</h1>
              <p className="text-sm text-slate-500">Un solo código QR para todos tus negocios favoritos</p>
            </div>
          </div>

          {error && (
            <div role="alert" className="mb-5 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label htmlFor="cus-name" className="mb-1.5 block text-sm font-medium text-slate-700">
                Nombre completo
              </label>
              <input
                id="cus-name"
                required
                autoComplete="name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Ej. Carlos Pérez"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <PhoneInput
              label="Número de celular"
              helperText="Selecciona tu país y escribe tu número a 10 dígitos sin la lada."
              countryCode={dialCode}
              localNumber={localPhone}
              onCountryChange={setDialCode}
              onLocalNumberChange={setLocalPhone}
            />

            <div>
              <label htmlFor="cus-email" className="mb-1.5 block text-sm font-medium text-slate-700">
                Correo electrónico <span className="font-normal text-slate-400">(opcional)</span>
              </label>
              <input
                id="cus-email"
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="carlos@correo.com"
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <div>
              <label htmlFor="cus-password" className="mb-1.5 block text-sm font-medium text-slate-700">
                Contraseña
              </label>
              <input
                id="cus-password"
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
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="min-h-[48px] w-full rounded-xl bg-emerald-600 py-3 text-sm font-semibold text-white transition-colors hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
            >
              {submitting ? 'Creando tu tarjeta...' : 'Crear mi tarjeta Kupo'}
            </button>
          </form>

          <p className="mt-6 text-center text-sm text-slate-600">
            ¿Ya tienes tu cuenta?{' '}
            <Link to="/login?tab=customer" className="font-semibold text-indigo-600 hover:underline">
              Inicia sesión
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
