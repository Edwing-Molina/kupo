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
    navigate('/login');
  };

  const roleLabels = {
    ADMIN: 'Administrador',
    RECEPTION: 'Recepción',
    CUSTOMER: 'Cliente',
  } as const;

  return (
    <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/90 backdrop-blur">
      <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3">
        <div className="flex items-center gap-6">
          <Link to="/" className="flex items-center gap-2 font-bold text-indigo-600 text-lg">
            <Ticket className="h-6 w-6" />
            <span>Kupo</span>
          </Link>

          <nav className="flex items-center gap-2 text-sm font-medium">
            {session.role === 'ADMIN' && (
              <>
                <Link
                  to="/admin"
                  className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 transition ${
                    location.pathname.startsWith('/admin')
                      ? 'bg-indigo-50 text-indigo-700'
                      : 'text-slate-600 hover:bg-slate-100'
                  }`}
                >
                  <ShieldCheck className="h-4 w-4" />
                  <span>Admin</span>
                </Link>
                <Link
                  to="/reception"
                  className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 transition ${
                    location.pathname.startsWith('/reception')
                      ? 'bg-indigo-50 text-indigo-700'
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
                className="flex items-center gap-1.5 rounded-lg bg-indigo-50 px-3 py-1.5 text-indigo-700"
              >
                <QrCode className="h-4 w-4" />
                <span>Mostrador</span>
              </Link>
            )}
            {session.role === 'CUSTOMER' && (
              <Link
                to="/app"
                className="flex items-center gap-1.5 rounded-lg bg-indigo-50 px-3 py-1.5 text-indigo-700"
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
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-100 cursor-pointer"
          >
            <LogOut className="h-4 w-4" />
            <span className="hidden sm:inline">Salir</span>
          </button>
        </div>
      </div>
    </header>
  );
}
