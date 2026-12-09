import { Link } from 'react-router-dom';
import {
  ArrowRight,
  BarChart3,
  CheckCircle2,
  Gift,
  QrCode,
  ShieldCheck,
  Sparkles,
  Stamp,
  Store,
  Ticket,
  UserCheck,
  Users,
} from 'lucide-react';
import { homePathForRole, useAuth } from '../context/AuthContext';

export function HomePage() {
  const { session } = useAuth();

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      {/* Navbar promocional */}
      <header className="sticky top-0 z-30 border-b border-slate-200/80 bg-white/90 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3.5">
          <Link to="/" className="flex items-center gap-2 font-bold text-indigo-600 text-xl tracking-tight">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-600 text-white">
              <Ticket className="h-5 w-5" />
            </span>
            <span>Kupo</span>
          </Link>

          <nav aria-label="Navegación principal" className="hidden items-center gap-6 text-sm font-medium text-slate-600 md:flex">
            <a href="#como-funciona" className="transition-colors hover:text-indigo-600">
              Cómo funciona
            </a>
            <a href="#para-negocios" className="transition-colors hover:text-indigo-600">
              Para negocios
            </a>
            <a href="#para-clientes" className="transition-colors hover:text-indigo-600">
              Para clientes
            </a>
          </nav>

          <div className="flex items-center gap-2.5">
            {session ? (
              <Link
                to={homePathForRole(session.role)}
                className="inline-flex min-h-[44px] items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-indigo-700"
              >
                <span>Ir a mi panel</span>
                <ArrowRight className="h-4 w-4" />
              </Link>
            ) : (
              <>
                <Link
                  to="/login"
                  className="inline-flex min-h-[44px] items-center rounded-xl px-3.5 py-2 text-sm font-semibold text-slate-700 transition-colors hover:bg-slate-100"
                >
                  Iniciar sesión
                </Link>
                <Link
                  to="/register/business"
                  className="inline-flex min-h-[44px] items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-indigo-700"
                >
                  <span>Registrar negocio</span>
                </Link>
              </>
            )}
          </div>
        </div>
      </header>

      <main>
        {/* Hero */}
        <section className="relative overflow-hidden bg-gradient-to-b from-indigo-50/80 via-white to-slate-50 px-4 pb-16 pt-12 sm:pt-20">
          <div className="mx-auto grid max-w-6xl items-center gap-12 lg:grid-cols-12">
            <div className="space-y-6 lg:col-span-7">
              <div className="inline-flex items-center gap-2 rounded-full border border-indigo-200 bg-indigo-50 px-3.5 py-1.5 text-xs font-semibold text-indigo-700">
                <Sparkles className="h-3.5 w-3.5" />
                <span>Lealtad digital sin apps que descargar</span>
              </div>

              <h1 className="text-4xl font-extrabold tracking-tight text-slate-900 sm:text-5xl lg:leading-[1.12]">
                Convierte cada visita en{' '}
                <span className="text-indigo-600">clientes frecuentes</span> con sellos y cupones digitales
              </h1>

              <p className="max-w-xl text-base leading-relaxed text-slate-600 sm:text-lg">
                Kupo reemplaza las tarjetas de cartón por un código QR único en el navegador. Tus clientes acumulan
                sellos al instante y tu equipo en recepción canjea cupones de forma segura y sin doble uso.
              </p>

              {/* CTAs principales */}
              <div className="flex flex-col gap-3 pt-2 sm:flex-row sm:flex-wrap">
                <Link
                  to="/register/business"
                  className="inline-flex min-h-[48px] items-center justify-center gap-2 rounded-xl bg-indigo-600 px-6 py-3 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700"
                >
                  <Store className="h-4 w-4" />
                  <span>Dar de alta mi negocio</span>
                  <ArrowRight className="h-4 w-4" />
                </Link>
                <Link
                  to="/register/customer"
                  className="inline-flex min-h-[48px] items-center justify-center gap-2 rounded-xl border border-emerald-300 bg-emerald-50 px-6 py-3 text-sm font-semibold text-emerald-800 transition-colors hover:bg-emerald-100"
                >
                  <QrCode className="h-4 w-4" />
                  <span>Soy cliente — Crear mi QR</span>
                </Link>
              </div>

              <div className="flex flex-wrap items-center gap-x-6 gap-y-2 pt-2 text-sm text-slate-600">
                <Link to="/login?tab=staff" className="font-medium text-indigo-700 hover:underline">
                  Acceso para Negocios y Recepción →
                </Link>
                <Link to="/login?tab=customer" className="font-medium text-emerald-700 hover:underline">
                  Acceso para Clientes →
                </Link>
              </div>
            </div>

            {/* Vista previa visual interactiva */}
            <div className="lg:col-span-5">
              <div className="mx-auto max-w-sm rounded-3xl border border-slate-200 bg-white p-5 shadow-xl shadow-indigo-950/5">
                <div className="rounded-2xl bg-gradient-to-br from-indigo-600 to-indigo-800 p-5 text-white">
                  <div className="flex items-center justify-between">
                    <div>
                      <p className="text-xs font-medium uppercase tracking-wider text-indigo-200">Tarjeta Kupo</p>
                      <p className="mt-0.5 text-lg font-bold">Café Montejo</p>
                    </div>
                    <span className="rounded-full bg-white/15 px-3 py-1 text-xs font-bold">6 / 8 sellos</span>
                  </div>
                  <div className="mt-4 grid grid-cols-8 gap-1.5">
                    {[1, 2, 3, 4, 5, 6, 7, 8].map((n) => (
                      <div
                        key={n}
                        className={`flex aspect-square items-center justify-center rounded-full text-xs font-bold ${
                          n <= 6 ? 'bg-white text-indigo-700' : 'border border-dashed border-indigo-300/70 text-indigo-200'
                        }`}
                      >
                        {n}
                      </div>
                    ))}
                  </div>
                </div>

                <div className="mt-4 space-y-2.5">
                  <div className="flex items-center justify-between rounded-xl border border-emerald-200 bg-emerald-50/70 px-4 py-3">
                    <div className="flex items-center gap-3">
                      <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-emerald-600 text-white">
                        <Gift className="h-4 w-4" />
                      </span>
                      <div>
                        <p className="text-xs font-semibold text-emerald-800">Premio de Lealtad</p>
                        <p className="text-sm font-bold text-slate-900">Café americano gratis</p>
                      </div>
                    </div>
                    <span className="rounded-lg bg-white px-2.5 py-1 font-mono text-xs font-bold text-slate-700 border border-emerald-200">
                      ACTIVO
                    </span>
                  </div>

                  <div className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50 px-4 py-3">
                    <div className="flex items-center gap-3">
                      <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-indigo-100 text-indigo-700">
                        <Ticket className="h-4 w-4" />
                      </span>
                      <div>
                        <p className="text-xs font-semibold text-slate-500">Cupón de campaña</p>
                        <p className="text-sm font-bold text-slate-900">20% OFF en tu compra</p>
                      </div>
                    </div>
                    <span className="rounded-lg bg-white px-2.5 py-1 font-mono text-xs font-bold text-indigo-700 border border-slate-200">
                      VERANO20
                    </span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Cómo funciona */}
        <section id="como-funciona" className="mx-auto max-w-6xl px-4 py-16">
          <div className="mx-auto max-w-2xl text-center">
            <h2 className="text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
              Cómo funciona Kupo en tu mostrador
            </h2>
            <p className="mt-2 text-base text-slate-600">
              Diseñado para operar en segundos sin frenar la fila de caja.
            </p>
          </div>

          <div className="mt-10 grid gap-6 md:grid-cols-3">
            {[
              {
                icon: QrCode,
                step: 'Paso 1',
                title: 'El cliente muestra su QR o teléfono',
                desc: 'Cada cliente tiene un QR personal en su navegador o puede dictar su número sin recordar códigos complicados.',
              },
              {
                icon: Stamp,
                step: 'Paso 2',
                title: 'Recepción registra el sello o canje',
                desc: 'Desde celular, tablet o PC, recepción escanea y suma un sello o confirma la redención con cálculo exacto del descuento.',
              },
              {
                icon: Gift,
                step: 'Paso 3',
                title: 'Recompensa automática al completar la meta',
                desc: 'Al juntar los sellos configurados, Kupo emite automáticamente un cupón premio personal listo para la siguiente visita.',
              },
            ].map(({ icon: Icon, step, title, desc }) => (
              <div key={step} className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
                <div className="mb-4 flex items-center justify-between">
                  <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
                    <Icon className="h-5 w-5" />
                  </span>
                  <span className="text-xs font-bold uppercase tracking-wider text-slate-400">{step}</span>
                </div>
                <h3 className="text-lg font-bold text-slate-900">{title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-slate-600">{desc}</p>
              </div>
            ))}
          </div>
        </section>

        {/* Secciones por audiencia: Negocios vs Clientes */}
        <section className="border-t border-slate-200 bg-white px-4 py-16">
          <div className="mx-auto grid max-w-6xl gap-8 lg:grid-cols-2">
            {/* Para Negocios */}
            <div id="para-negocios" className="flex flex-col justify-between rounded-3xl border border-indigo-200 bg-indigo-50/40 p-8">
              <div>
                <div className="inline-flex items-center gap-2 rounded-full bg-indigo-100 px-3 py-1 text-xs font-bold text-indigo-800">
                  <Store className="h-3.5 w-3.5" />
                  Para Negocios Físicos
                </div>
                <h2 className="mt-4 text-2xl font-bold text-slate-900">
                  Control total sobre tus campañas, sellos y equipo de caja
                </h2>
                <ul className="mt-6 space-y-3 text-sm text-slate-700">
                  {[
                    { icon: Stamp, text: 'Define tu meta de sellos, premio y vigencia en días, semanas, meses o años.' },
                    { icon: Ticket, text: 'Crea cupones de porcentaje, monto fijo o recompensas 2x1 / producto gratis.' },
                    { icon: Users, text: 'Crea y desactiva cuentas de Recepción con bloqueo inmediato.' },
                    { icon: ShieldCheck, text: 'Protección anti-fraude: límite diario de sellos y cero doble redención.' },
                    { icon: BarChart3, text: 'Consulta métricas e historial de canjes en tiempo real.' },
                  ].map(({ icon: Icon, text }) => (
                    <li key={text} className="flex items-start gap-2.5">
                      <Icon className="mt-0.5 h-4 w-4 shrink-0 text-indigo-600" />
                      <span>{text}</span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="mt-8 flex flex-wrap gap-3">
                <Link
                  to="/register/business"
                  className="inline-flex min-h-[44px] items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-indigo-700"
                >
                  <span>Registrar mi negocio</span>
                  <ArrowRight className="h-4 w-4" />
                </Link>
                <Link
                  to="/login?tab=staff"
                  className="inline-flex min-h-[44px] items-center rounded-xl border border-indigo-200 bg-white px-5 py-2.5 text-sm font-semibold text-indigo-700 transition-colors hover:bg-indigo-50"
                >
                  Entrar como Admin / Recepción
                </Link>
              </div>
            </div>

            {/* Para Clientes */}
            <div id="para-clientes" className="flex flex-col justify-between rounded-3xl border border-emerald-200 bg-emerald-50/40 p-8">
              <div>
                <div className="inline-flex items-center gap-2 rounded-full bg-emerald-100 px-3 py-1 text-xs font-bold text-emerald-800">
                  <UserCheck className="h-3.5 w-3.5" />
                  Para Clientes
                </div>
                <h2 className="mt-4 text-2xl font-bold text-slate-900">
                  Una sola tarjeta digital para todos tus lugares favoritos
                </h2>
                <ul className="mt-6 space-y-3 text-sm text-slate-700">
                  {[
                    'Nunca vuelvas a perder una tarjeta de sellos de papel.',
                    'Muestra tu código QR personal en pantalla completa al pagar.',
                    'Descubre cupones activos y premios ganados ordenados en un solo lugar.',
                    'Consulta el avance de tus sellos y tu historial cuando quieras.',
                  ].map((text) => (
                    <li key={text} className="flex items-start gap-2.5">
                      <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      <span>{text}</span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="mt-8 flex flex-wrap gap-3">
                <Link
                  to="/register/customer"
                  className="inline-flex min-h-[44px] items-center gap-2 rounded-xl bg-emerald-600 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-emerald-700"
                >
                  <span>Crear mi cuenta gratis</span>
                  <ArrowRight className="h-4 w-4" />
                </Link>
                <Link
                  to="/login?tab=customer"
                  className="inline-flex min-h-[44px] items-center rounded-xl border border-emerald-200 bg-white px-5 py-2.5 text-sm font-semibold text-emerald-800 transition-colors hover:bg-emerald-50"
                >
                  Ya tengo cuenta
                </Link>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-slate-200 bg-slate-50 px-4 py-8">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 text-sm text-slate-500 sm:flex-row">
          <div className="flex items-center gap-2 font-semibold text-slate-700">
            <Ticket className="h-4 w-4 text-indigo-600" />
            <span>Kupo — Lealtad y Cupones</span>
          </div>
          <div className="flex flex-wrap gap-5">
            <Link to="/register/business" className="hover:text-indigo-600">Registrar negocio</Link>
            <Link to="/register/customer" className="hover:text-indigo-600">Crear cuenta cliente</Link>
            <Link to="/login" className="hover:text-indigo-600">Iniciar sesión</Link>
          </div>
        </div>
      </footer>
    </div>
  );
}
