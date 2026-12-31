import { useEffect, useState, type FormEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowRight, CheckCircle2 } from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { resetPassword } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { KupoLogo } from '../components/KupoLogo';
import { PasswordInput } from '../components/PasswordInput';

export function ResetPasswordPage() {
  const { session, logout } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [token] = useState(() => params.get('token') ?? '');

  // ADR 0006: limpiar ?token= de la barra de direcciones e historial al montar.
  useEffect(() => {
    if (window.location.search.includes('token=')) {
      window.history.replaceState({}, '', '/reset-password');
    }
  }, []);

  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);

    if (!token) {
      setError('El enlace de recuperación es inválido o está incompleto.');
      return;
    }
    if (newPassword.length < 8 || newPassword.length > 128) {
      setError('La contraseña debe tener entre 8 y 128 caracteres.');
      return;
    }
    if (newPassword !== confirmPassword) {
      setError('Las contraseñas no coinciden.');
      return;
    }

    setSubmitting(true);
    try {
      await resetPassword(token, newPassword);
      setDone(true);
    } catch (err) {
      setError(friendlyErrorMessage(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-50 px-4 py-12">
      <div className="w-full max-w-md space-y-6">
        <div className="flex justify-center">
          <Link to="/" aria-label="Kupo — Inicio">
            <KupoLogo size="lg" />
          </Link>
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
          <h1 className="text-xl font-bold text-slate-900">Nueva contraseña</h1>
          <p className="mt-1.5 text-sm text-slate-600">
            Elige una nueva contraseña segura de al menos 8 caracteres.
          </p>

          {error && (
            <div role="alert" className="mt-4 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
              {error}
            </div>
          )}

          {done ? (
            <div className="mt-5 space-y-4">
              <div className="flex items-start gap-3 rounded-xl border border-emerald-200 bg-emerald-50 p-4 text-sm text-emerald-900">
                <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-emerald-600" />
                <div>
                  <p className="font-semibold">Contraseña actualizada</p>
                  <p className="mt-1 text-emerald-800">
                    Ya puedes iniciar sesión con tu nueva contraseña. Tus sesiones anteriores se cerraron por seguridad.
                  </p>
                </div>
              </div>
              {session ? (
                <button
                  type="button"
                  onClick={() => void logout(() => navigate('/login', { replace: true }))}
                  className="inline-flex min-h-[44px] w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-indigo-700"
                >
                  <span>Cerrar sesión actual e iniciar sesión</span>
                  <ArrowRight className="h-4 w-4" />
                </button>
              ) : (
                <Link
                  to="/login"
                  className="inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-indigo-700"
                >
                  <span>Ir a iniciar sesión</span>
                  <ArrowRight className="h-4 w-4" />
                </Link>
              )}
            </div>
          ) : (
            <form onSubmit={handleSubmit} className="mt-5 space-y-4">
              <PasswordInput
                id="reset-new-password"
                label="Nueva contraseña"
                value={newPassword}
                onChange={setNewPassword}
                autoComplete="new-password"
                required
              />
              <PasswordInput
                id="reset-confirm-password"
                label="Confirmar contraseña"
                value={confirmPassword}
                onChange={setConfirmPassword}
                autoComplete="new-password"
                required
              />

              <button
                type="submit"
                disabled={submitting}
                className="min-h-[44px] w-full cursor-pointer rounded-xl bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-indigo-700 disabled:opacity-60"
              >
                {submitting ? 'Guardando...' : 'Guardar nueva contraseña'}
              </button>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
