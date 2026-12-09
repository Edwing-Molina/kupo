import { useEffect, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import { Gift, Maximize2, RefreshCw, Stamp, Ticket, X } from 'lucide-react';
import { ApiError, apiRequest, type CustomerPortalResponse } from '../lib/api';
import { formatCents, formatDateTimeLocal } from '../lib/money';

export function CustomerPortalPage() {
  const [portal, setPortal] = useState<CustomerPortalResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [qrFullscreen, setQrFullscreen] = useState(false);

  const loadPortal = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await apiRequest<CustomerPortalResponse>('/api/v1/customer/portal');
      setPortal(data);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'No se pudo cargar tu tarjeta Kupo.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadPortal();
  }, []);

  if (loading) {
    return <div className="mx-auto max-w-2xl px-4 py-12 text-center text-sm text-slate-500">Cargando tu tarjeta Kupo...</div>;
  }

  if (error || !portal) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-12">
        <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-700">{error ?? 'Error al cargar'}</div>
      </div>
    );
  }

  return (
    <main className="mx-auto max-w-2xl space-y-6 px-4 py-6">
      {/* Tarjeta QR Personal */}
      <section className="rounded-2xl bg-gradient-to-br from-indigo-600 to-indigo-800 p-6 text-white shadow-md">
        <div className="flex items-start justify-between">
          <div>
            <p className="text-xs font-medium uppercase tracking-wider text-indigo-200">Mi Tarjeta Kupo</p>
            <h1 className="mt-1 text-2xl font-bold">{portal.Name}</h1>
            <p className="text-sm text-indigo-200">{portal.Phone}</p>
          </div>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => void loadPortal()}
              title="Actualizar"
              className="rounded-lg bg-white/15 p-2 hover:bg-white/25 cursor-pointer"
            >
              <RefreshCw className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => setQrFullscreen(true)}
              title="Mostrar QR en pantalla completa"
              className="rounded-lg bg-white/15 p-2 hover:bg-white/25 cursor-pointer"
            >
              <Maximize2 className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="mt-6 flex flex-col items-center rounded-2xl bg-white p-5 text-slate-900">
          <QRCodeSVG value={portal.QRToken} size={184} level="M" />
          <p className="mt-3 text-xs text-slate-500">Muestra este código en recepción para acumular sellos o canjear cupones</p>
        </div>
      </section>

      {/* Tarjetas de Sellos por Negocio */}
      <section className="space-y-3">
        <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
          <Stamp className="h-5 w-5 text-indigo-600" />
          Mis Tarjetas de Sellos
        </h2>
        {portal.StampCards.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-6 text-center text-sm text-slate-500">
            Aún no tienes sellos registrados. Muestra tu QR en tu próxima visita.
          </div>
        ) : (
          <div className="grid gap-4">
            {portal.StampCards.map((card) => (
              <div key={card.BusinessID} className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
                <div className="flex items-center justify-between">
                  <div>
                    <h3 className="font-bold text-slate-900">{card.BusinessName}</h3>
                    {card.RewardTitle && (
                      <p className="text-xs text-emerald-700 font-medium mt-0.5">Meta: {card.RewardTitle}</p>
                    )}
                  </div>
                  <span className="rounded-full bg-indigo-50 px-3 py-1 text-sm font-bold text-indigo-700">
                    {card.ActiveStamps} / {card.StampsGoal}
                  </span>
                </div>
                <div className="mt-4 flex flex-wrap gap-2">
                  {Array.from({ length: card.StampsGoal }).map((_, idx) => {
                    const filled = idx < card.ActiveStamps;
                    return (
                      <div
                        key={idx}
                        className={`flex h-9 w-9 items-center justify-center rounded-full border text-xs font-bold ${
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
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Cupones Disponibles */}
      <section className="space-y-3">
        <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
          <Ticket className="h-5 w-5 text-emerald-600" />
          Cupones Disponibles
        </h2>
        {portal.Coupons.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-6 text-center text-sm text-slate-500">
            No tienes cupones activos en este momento.
          </div>
        ) : (
          <div className="grid gap-3">
            {portal.Coupons.map((cpn) => (
              <div key={cpn.ID} className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-semibold text-slate-500">{cpn.BusinessName}</span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                          cpn.IsPersonal ? 'bg-emerald-100 text-emerald-800' : 'bg-indigo-100 text-indigo-800'
                        }`}
                      >
                        {cpn.IsPersonal ? 'Premio de Lealtad' : 'Campaña Pública'}
                      </span>
                    </div>
                    <p className="mt-1 text-base font-bold text-slate-900">
                      {cpn.DiscountType === 'PERCENTAGE' && `${cpn.DiscountValue}% de descuento`}
                      {cpn.DiscountType === 'FIXED_AMOUNT' && `${formatCents(cpn.DiscountValue, cpn.Currency)} de descuento`}
                      {cpn.DiscountType === 'FREE_REWARD' && cpn.RewardTitle}
                    </p>
                    <p className="mt-1 text-xs text-slate-500">
                      Vence: {formatDateTimeLocal(cpn.ExpiresAt)}
                      {cpn.MinOrderAmount > 0 && ` · Mínimo: ${formatCents(cpn.MinOrderAmount, cpn.Currency)}`}
                    </p>
                  </div>
                  <div className="rounded-xl border border-dashed border-slate-300 bg-slate-50 px-3 py-1.5 font-mono text-sm font-bold text-slate-800">
                    {cpn.Code}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Historial de Redenciones */}
      <section className="space-y-3">
        <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
          <Gift className="h-5 w-5 text-slate-600" />
          Historial de Canjes
        </h2>
        {portal.Redemptions.length === 0 ? (
          <p className="text-sm text-slate-500">Todavía no has canjeado cupones.</p>
        ) : (
          <div className="divide-y divide-slate-100 rounded-2xl border border-slate-200 bg-white">
            {portal.Redemptions.map((r) => (
              <div key={r.ID} className="flex items-center justify-between px-4 py-3 text-sm">
                <div>
                  <p className="font-semibold text-slate-900">
                    {r.BusinessName} · <span className="font-mono text-indigo-700">{r.CouponCode}</span>
                  </p>
                  <p className="text-xs text-slate-500">{formatDateTimeLocal(r.RedeemedAt)}</p>
                </div>
                {r.DiscountAmount > 0 && (
                  <span className="font-semibold text-emerald-700">
                    -{formatCents(r.DiscountAmount, r.Currency)}
                  </span>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Modal QR Pantalla Completa */}
      {qrFullscreen && (
        <div className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-white p-6">
          <button
            type="button"
            onClick={() => setQrFullscreen(false)}
            className="absolute right-4 top-4 rounded-full bg-slate-100 p-3 text-slate-700 hover:bg-slate-200 cursor-pointer"
          >
            <X className="h-6 w-6" />
          </button>
          <p className="mb-2 text-lg font-bold text-slate-900">{portal.Name}</p>
          <p className="mb-6 text-sm text-slate-500">{portal.Phone}</p>
          <QRCodeSVG value={portal.QRToken} size={280} level="M" />
        </div>
      )}
    </main>
  );
}
