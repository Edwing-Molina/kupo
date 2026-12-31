import { useEffect, useState } from 'react';
import { NavLink, useLocation } from 'react-router-dom';
import { QRCodeSVG } from 'qrcode.react';
import { Clock, ExternalLink, Gift, MapPin, Maximize2, QrCode, RefreshCw, Sparkles, Stamp, Ticket, Wallet, X } from 'lucide-react';
import {
  apiRequest,
  downloadAppleWalletPass,
  issueGoogleWalletPass,
  type CustomerPortalResponse,
} from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { formatCents, formatDateTimeLocal } from '../lib/money';
import { isSafeGoogleMapsURL } from '../lib/location/mapsUrl';
import { InstallShortcutButton } from '../components/InstallShortcutButton';

type CustomerSection = 'home' | 'stamps' | 'history';

function isSafeImageURL(url?: string | null): url is string {
  if (!url) return false;
  try {
    const parsed = new URL(url);
    return (
      parsed.protocol === 'https:' ||
      (parsed.protocol === 'http:' && (parsed.hostname === 'localhost' || parsed.hostname === '127.0.0.1'))
    );
  } catch {
    return false;
  }
}

function safeBrandColor(hex?: string): string | undefined {
  return hex && /^#[0-9A-Fa-f]{6}$/.test(hex) ? hex : undefined;
}

export function CustomerPortalPage() {
  const location = useLocation();
  const [portal, setPortal] = useState<CustomerPortalResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [walletBusy, setWalletBusy] = useState<string | null>(null);
  const [walletFeedback, setWalletFeedback] = useState<string | null>(null);
  const [qrFullscreen, setQrFullscreen] = useState(false);

  const handleAddAppleWallet = async (businessId: string) => {
    setWalletBusy(`apple:${businessId}`);
    setWalletFeedback(null);
    try {
      await downloadAppleWalletPass(businessId);
    } catch (err) {
      setWalletFeedback(friendlyErrorMessage(err, 'No pudimos generar tu pase de Apple Wallet.'));
    } finally {
      setWalletBusy(null);
    }
  };

  const handleAddGoogleWallet = async (businessId: string) => {
    setWalletBusy(`google:${businessId}`);
    setWalletFeedback(null);
    try {
      const { save_url } = await issueGoogleWalletPass(businessId);
      if (!save_url.startsWith('https://pay.google.com/gp/v/save/')) {
        throw new Error('Invalid Google Wallet URL');
      }
      window.open(save_url, '_blank', 'noopener,noreferrer');
    } catch (err) {
      setWalletFeedback(friendlyErrorMessage(err, 'No pudimos generar tu pase de Google Wallet.'));
    } finally {
      setWalletBusy(null);
    }
  };

  const section: CustomerSection = location.pathname.endsWith('/stamps')
    ? 'stamps'
    : location.pathname.endsWith('/history')
      ? 'history'
      : 'home';

  const loadPortal = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await apiRequest<CustomerPortalResponse>('/api/v1/customer/portal');
      setPortal(data);
    } catch (err) {
      setError(friendlyErrorMessage(err, 'No pudimos cargar tu tarjeta Kupo. Intenta actualizar.'));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadPortal();
  }, []);

  const tabs = [
    { to: '/app', id: 'home', label: 'QR y Cupones', icon: QrCode, count: portal?.Coupons.length ?? 0 },
    { to: '/app/stamps', id: 'stamps', label: 'Mis Sellos', icon: Stamp, count: portal?.StampCards.length ?? 0 },
    { to: '/app/history', id: 'history', label: 'Historial', icon: Clock, count: portal?.Redemptions.length ?? 0 },
  ] as const;

  if (loading) {
    return (
      <main className="mx-auto max-w-2xl px-4 py-12">
        <div className="animate-pulse space-y-4">
          <div className="h-64 rounded-2xl bg-slate-200" />
          <div className="h-24 rounded-2xl bg-slate-200" />
        </div>
      </main>
    );
  }

  if (error || !portal) {
    return (
      <main className="mx-auto max-w-2xl px-4 py-12 space-y-4">
        <div className="rounded-2xl border border-red-200 bg-red-50 p-5 text-sm text-red-800">
          {error ?? 'No se pudo cargar tu información.'}
        </div>
        <button
          type="button"
          onClick={() => void loadPortal()}
          className="inline-flex min-h-[44px] items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 cursor-pointer"
        >
          <RefreshCw className="h-4 w-4" />
          Reintentar
        </button>
      </main>
    );
  }

  return (
    <div className="pb-24 sm:pb-10">
      <main className="mx-auto max-w-2xl space-y-6 px-4 py-6">
        {/* Navegación por apartados en escritorio/tablet */}
        <nav aria-label="Secciones de mi cuenta" className="hidden grid-cols-3 gap-2 rounded-2xl border border-slate-200 bg-white p-1.5 shadow-xs sm:grid">
          {tabs.map(({ to, id, label, icon: Icon, count }) => (
            <NavLink
              key={id}
              to={to}
              end={id === 'home'}
              className={({ isActive }) =>
                `flex min-h-[44px] items-center justify-center gap-2 rounded-xl px-3 py-2 text-sm font-semibold transition-colors ${
                  isActive ? 'bg-indigo-600 text-white shadow-xs' : 'text-slate-600 hover:bg-slate-100'
                }`
              }
            >
              <Icon className="h-4 w-4" />
              <span>{label}</span>
              {count > 0 && (
                <span className="rounded-full bg-black/10 px-2 py-0.5 text-xs font-bold">{count}</span>
              )}
            </NavLink>
          ))}
        </nav>

        {/* APARTADO 1 (MAIN): ÚNICAMENTE QR PERSONAL + CUPONES ACTIVOS / NUEVOS */}
        {section === 'home' && (
          <div className="space-y-6">
            <section className="rounded-3xl bg-gradient-to-br from-indigo-600 to-indigo-800 p-6 text-white shadow-md">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="text-xs font-semibold uppercase tracking-wider text-indigo-200">Mi Tarjeta Kupo</p>
                  <h1 className="mt-1 text-2xl font-bold">{portal.Name}</h1>
                  <p className="text-sm text-indigo-200">{portal.Phone}</p>
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => void loadPortal()}
                    aria-label="Actualizar tarjeta y cupones"
                    className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/15 transition-colors hover:bg-white/25 cursor-pointer"
                  >
                    <RefreshCw className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={() => setQrFullscreen(true)}
                    aria-label="Ampliar código QR en pantalla completa"
                    className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/15 transition-colors hover:bg-white/25 cursor-pointer"
                  >
                    <Maximize2 className="h-4 w-4" />
                  </button>
                </div>
              </div>

              <div className="mt-5 flex flex-col items-center rounded-2xl bg-white p-5 text-slate-900">
                <QRCodeSVG value={portal.QRToken} size={196} level="M" />
                <p className="mt-3 text-center text-xs font-medium text-slate-600">
                  Muestra este QR en recepción para sumar sellos o canjear tus cupones
                </p>
              </div>
            </section>

            {/* RF22: Acceso directo / instalación PWA */}
            <InstallShortcutButton variant="card" />

            {/* Cupones nuevos y activos */}
            <section className="space-y-3">
              <div className="flex items-center justify-between">
                <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
                  <Ticket className="h-5 w-5 text-emerald-600" />
                  Cupones Activos y Nuevos
                </h2>
                <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700">
                  {portal.Coupons.length} disponibles
                </span>
              </div>

              {portal.Coupons.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-7 text-center space-y-2">
                  <Sparkles className="mx-auto h-7 w-7 text-slate-400" />
                  <p className="text-sm font-semibold text-slate-700">Todavía no tienes cupones activos</p>
                  <p className="text-xs text-slate-500">
                    Cuando visites un negocio afiliado y acumules sellos o lancen promociones públicas, aparecerán aquí.
                  </p>
                </div>
              ) : (
                <div className="grid gap-3">
                  {portal.Coupons.map((cpn) => (
                    <article key={cpn.ID} className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs">
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="space-y-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-xs font-semibold text-slate-500">{cpn.BusinessName}</span>
                            <span
                              className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                                cpn.IsPersonal
                                  ? 'bg-emerald-100 text-emerald-800'
                                  : 'bg-indigo-100 text-indigo-800'
                              }`}
                            >
                              {cpn.IsPersonal ? 'Nuevo premio ganado' : 'Promoción activa'}
                            </span>
                          </div>
                          <p className="text-base font-bold text-slate-900">
                            {cpn.DiscountType === 'PERCENTAGE' && `${cpn.DiscountValue}% de descuento`}
                            {cpn.DiscountType === 'FIXED_AMOUNT' &&
                              `${formatCents(cpn.DiscountValue, cpn.Currency)} de descuento`}
                            {cpn.DiscountType === 'FREE_REWARD' && cpn.RewardTitle}
                          </p>
                          <p className="text-xs text-slate-500">
                            Válido hasta {formatDateTimeLocal(cpn.ExpiresAt)}
                            {cpn.MinOrderAmount > 0 &&
                              ` · Compra mínima: ${formatCents(cpn.MinOrderAmount, cpn.Currency)}`}
                          </p>
                        </div>

                        <div className="rounded-xl border border-dashed border-indigo-300 bg-indigo-50/60 px-3.5 py-2 font-mono text-sm font-bold text-indigo-800">
                          {cpn.Code}
                        </div>
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}

        {/* APARTADO 2: MIS TARJETAS DE SELLOS */}
        {section === 'stamps' && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h1 className="flex items-center gap-2 text-2xl font-bold text-slate-900">
                  <Stamp className="h-6 w-6 text-indigo-600" />
                  Mis Sellos
                </h1>
                <p className="text-sm text-slate-500">Tu progreso actual en cada negocio que visitas</p>
              </div>
              <button
                type="button"
                onClick={() => void loadPortal()}
                aria-label="Actualizar sellos"
                className="flex h-11 w-11 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 cursor-pointer"
              >
                <RefreshCw className="h-4 w-4" />
              </button>
            </div>

            {walletFeedback && (
              <div role="alert" className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
                {walletFeedback}
              </div>
            )}

            {portal.StampCards.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-8 text-center space-y-2">
                <Stamp className="mx-auto h-8 w-8 text-slate-400" />
                <p className="text-sm font-semibold text-slate-700">Aún no tienes sellos registrados</p>
                <p className="text-xs text-slate-500">
                  Muestra tu código QR en recepción en tu próxima compra para empezar a llenar tu primera tarjeta.
                </p>
              </div>
            ) : (
              <div className="grid gap-4">
                {portal.StampCards.map((card) => {
                  const brandColor = safeBrandColor(card.BrandColor);
                  return (
                  <article
                    key={card.BusinessID}
                    style={brandColor ? { borderTopColor: brandColor, borderTopWidth: '4px' } : undefined}
                    className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs"
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-3 min-w-0">
                        {isSafeImageURL(card.LogoURL) && (
                          <img
                            src={card.LogoURL}
                            alt={`Logo de ${card.BusinessName}`}
                            referrerPolicy="no-referrer"
                            className="h-11 w-11 shrink-0 rounded-xl border border-slate-200 bg-white object-contain p-0.5"
                          />
                        )}
                        <div className="min-w-0">
                          <h2 className="truncate text-base font-bold text-slate-900">{card.BusinessName}</h2>
                          {card.RewardTitle && (
                            <p className="mt-0.5 text-xs font-medium text-emerald-700">Premio al completar: {card.RewardTitle}</p>
                          )}
                        </div>
                      </div>
                      <span className="shrink-0 rounded-full bg-indigo-50 px-3 py-1 text-sm font-bold text-indigo-700">
                        {card.ActiveStamps} / {card.StampsGoal}
                      </span>
                    </div>

                    {card.Address && (
                      <p className="mt-2.5 flex items-start gap-1.5 text-xs text-slate-600">
                        <MapPin className="mt-0.5 h-3.5 w-3.5 shrink-0 text-slate-400" />
                        <span className="leading-snug">{card.Address}</span>
                      </p>
                    )}

                    <div className="mt-4 flex flex-wrap gap-2">
                      {Array.from({ length: card.StampsGoal }).map((_, idx) => {
                        const filled = idx < card.ActiveStamps;
                        return (
                          <div
                            key={idx}
                            aria-label={filled ? `Sello ${idx + 1} completado` : `Sello ${idx + 1} pendiente`}
                            style={filled && brandColor ? { backgroundColor: brandColor, borderColor: brandColor } : undefined}
                            className={`flex h-10 w-10 items-center justify-center rounded-full border text-xs font-bold ${
                              filled
                                ? 'border-indigo-600 bg-indigo-600 text-white'
                                : 'border-dashed border-slate-300 bg-slate-50 text-slate-400'
                            }`}
                          >
                            {idx + 1}
                          </div>
                        );
                      })}
                    </div>

                    {(isSafeGoogleMapsURL(card.MapsURL) || portal.apple_wallet_enabled || portal.google_wallet_enabled) && (
                      <div className="mt-4 flex flex-wrap gap-2 border-t border-slate-100 pt-4">
                        {isSafeGoogleMapsURL(card.MapsURL) && (
                          <a
                            href={card.MapsURL}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="inline-flex min-h-[44px] items-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50/70 px-3.5 py-2 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-100"
                          >
                            <MapPin className="h-4 w-4 shrink-0" />
                            <span>Cómo llegar</span>
                            <ExternalLink className="h-3.5 w-3.5 shrink-0" />
                          </a>
                        )}
                        {portal.apple_wallet_enabled && (
                          <button
                            type="button"
                            disabled={walletBusy === `apple:${card.BusinessID}`}
                            onClick={() => void handleAddAppleWallet(card.BusinessID)}
                            className="inline-flex min-h-[40px] items-center gap-2 rounded-xl bg-slate-900 px-3.5 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-60 cursor-pointer"
                          >
                            <Wallet className="h-4 w-4" />
                            <span>
                              {walletBusy === `apple:${card.BusinessID}`
                                ? 'Generando pase...'
                                : 'Añadir a Apple Wallet'}
                            </span>
                          </button>
                        )}
                        {portal.google_wallet_enabled && (
                          <button
                            type="button"
                            disabled={walletBusy === `google:${card.BusinessID}`}
                            onClick={() => void handleAddGoogleWallet(card.BusinessID)}
                            className="inline-flex min-h-[40px] items-center gap-2 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-60 cursor-pointer"
                          >
                            <Wallet className="h-4 w-4 text-emerald-600" />
                            <span>
                              {walletBusy === `google:${card.BusinessID}`
                                ? 'Abriendo Google Wallet...'
                                : 'Añadir a Google Wallet'}
                            </span>
                          </button>
                        )}
                      </div>
                    )}
                  </article>
                  );
                })}
              </div>
            )}
          </section>
        )}

        {/* APARTADO 3: HISTORIAL DE CANJES */}
        {section === 'history' && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h1 className="flex items-center gap-2 text-2xl font-bold text-slate-900">
                  <Gift className="h-6 w-6 text-indigo-600" />
                  Historial de Canjes
                </h1>
                <p className="text-sm text-slate-500">Todos los cupones y premios que ya disfrutaste</p>
              </div>
              <button
                type="button"
                onClick={() => void loadPortal()}
                aria-label="Actualizar historial"
                className="flex h-11 w-11 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 cursor-pointer"
              >
                <RefreshCw className="h-4 w-4" />
              </button>
            </div>

            {portal.Redemptions.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-8 text-center space-y-2">
                <Clock className="mx-auto h-8 w-8 text-slate-400" />
                <p className="text-sm font-semibold text-slate-700">Todavía no has canjeado cupones</p>
                <p className="text-xs text-slate-500">
                  Cada vez que canjees un descuento o premio en mostrador, quedará guardado en este historial.
                </p>
              </div>
            ) : (
              <div className="divide-y divide-slate-100 rounded-2xl border border-slate-200 bg-white shadow-xs">
                {portal.Redemptions.map((r) => (
                  <div key={r.ID} className="flex items-center justify-between gap-3 px-4 py-3.5 text-sm">
                    <div>
                      <p className="font-semibold text-slate-900">
                        {r.BusinessName}{' '}
                        <span className="ml-1 rounded bg-slate-100 px-2 py-0.5 font-mono text-xs text-indigo-700">
                          {r.CouponCode}
                        </span>
                      </p>
                      <p className="mt-0.5 text-xs text-slate-500">{formatDateTimeLocal(r.RedeemedAt)}</p>
                    </div>
                    <span className="shrink-0 font-semibold text-emerald-700">
                      {r.DiscountAmount > 0 ? `-${formatCents(r.DiscountAmount, r.Currency)}` : 'Premio canjeado'}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}
      </main>

      {/* Bottom Navigation fija en móvil (≤ 3 tabs, targets ≥ 44px) */}
      <nav
        aria-label="Navegación inferior cliente"
        className="fixed inset-x-0 bottom-0 z-30 border-t border-slate-200 bg-white/95 backdrop-blur sm:hidden"
      >
        <div className="mx-auto grid max-w-md grid-cols-3">
          {tabs.map(({ to, id, label, icon: Icon }) => (
            <NavLink
              key={id}
              to={to}
              end={id === 'home'}
              className={({ isActive }) =>
                `flex min-h-[56px] flex-col items-center justify-center gap-1 text-xs font-semibold transition-colors ${
                  isActive ? 'text-indigo-600' : 'text-slate-500 hover:text-slate-800'
                }`
              }
            >
              <Icon className="h-5 w-5" />
              <span>{label}</span>
            </NavLink>
          ))}
        </div>
      </nav>

      {/* Modal QR Pantalla Completa */}
      {qrFullscreen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Código QR personal en pantalla completa"
          className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-white p-6"
        >
          <button
            type="button"
            onClick={() => setQrFullscreen(false)}
            aria-label="Cerrar pantalla completa"
            className="absolute right-4 top-4 flex h-12 w-12 items-center justify-center rounded-full bg-slate-100 text-slate-700 hover:bg-slate-200 cursor-pointer"
          >
            <X className="h-6 w-6" />
          </button>
          <p className="mb-1 text-xl font-bold text-slate-900">{portal.Name}</p>
          <p className="mb-6 text-sm text-slate-500">{portal.Phone}</p>
          <QRCodeSVG value={portal.QRToken} size={280} level="M" />
          <p className="mt-6 text-xs text-slate-500">Sube el brillo de tu pantalla para facilitar el escaneo</p>
        </div>
      )}
    </div>
  );
}
