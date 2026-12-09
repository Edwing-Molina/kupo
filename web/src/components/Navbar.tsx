import { Link, useLocation, useNavigate } from 'react-router-dom';
import { LogOut, QrCode, ShieldCheck, Store, Ticket } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export function Navbar() {
  const { session, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  if (!session) return null;

  const handleLogout = async () => {
    await logout();
    navigate('/');
  };

  const roleLabels = {
    ADMIN: 'Administrador',
    RECEPTION: 'Recepción',
    CUSTOMER: 'Cliente',
  } as const;

  return (
    <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3">
        <div className="flex items-center gap-5">
          <div className="flex select-none items-center gap-2 font-bold text-indigo-600 text-lg">
            <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-600 text-white">
              <Ticket className="h-4 w-4" />
            </span>
            <span>Kupo</span>
          </div>

          <nav aria-label="Navegación del panel" className="flex items-center gap-1.5 text-sm font-medium">
            {session.role === 'ADMIN' && (
              <>
                <Link
                  to="/admin"
                  className={`flex min-h-[40px] items-center gap-1.5 rounded-lg px-3 py-1.5 transition-colors ${
                    location.pathname.startsWith('/admin')
                      ? 'bg-indigo-50 text-indigo-700 font-semibold'
                      : 'text-slate-600 hover:bg-slate-100'
                  }`}
                >
                  <ShieldCheck className="h-4 w-4" />
                  <span>Admin</span>
                </Link>
                <Link
                  to="/reception"
                  className={`flex min-h-[40px] items-center gap-1.5 rounded-lg px-3 py-1.5 transition-colors ${
                    location.pathname.startsWith('/reception')
                      ? 'bg-indigo-50 text-indigo-700 font-semibold'
                      : 'text-slate-600 hover:bg-slate-100'
                  }`}
                >
                  <Store className="h-4 w-4" />
                  <span>Recepción</span>
                </Link>
              </>
            )}
            {session.role === 'RECEPTION' && (
              <Link
                to="/reception"
                className="flex min-h-[40px] items-center gap-1.5 rounded-lg bg-indigo-50 px-3 py-1.5 font-semibold text-indigo-700"
              >
                <QrCode className="h-4 w-4" />
                <span>Mostrador</span>
              </Link>
            )}
            {session.role === 'CUSTOMER' && (
              <Link
                to="/app"
                className="flex min-h-[40px] items-center gap-1.5 rounded-lg bg-indigo-50 px-3 py-1.5 font-semibold text-indigo-700"
              >
                <QrCode className="h-4 w-4" />
                <span>Mi Tarjeta</span>
              </Link>
            )}
          </nav>
        </div>

        <div className="flex items-center gap-3">
          <span className="hidden rounded-full bg-slate-100 px-3 py-1 text-xs font-semibold text-slate-700 sm:inline-block">
            {roleLabels[session.role]}
          </span>
          <button
            type="button"
            onClick={handleLogout}
            aria-label="Cerrar sesión"
            className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-slate-200 px-3.5 py-1.5 text-sm font-medium text-slate-700 transition-colors hover:bg-slate-100 cursor-pointer"
          >
            <LogOut className="h-4 w-4" />
            <span className="hidden sm:inline">Salir</span>
          </button>
        </div>
      </div>
    </header>
  );
}
