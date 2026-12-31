import { useRef, useState, type FormEvent } from 'react';
import { CheckCircle2, Gift, Search, Stamp, Ticket, UserPlus } from 'lucide-react';
import {
  ApiError,
  apiRequest,
  type CouponRedemptionResponse,
  type CouponValidationResponse,
  type LookedUpCustomer,
  type StampGrantResponse,
} from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { formatCents, formatDateTimeLocal, parseMoneyToCents } from '../lib/money';
import { buildE164Phone, PhoneInput } from '../components/PhoneInput';
import { CurrencySelect } from '../components/CurrencySelect';
import { PasswordInput } from '../components/PasswordInput';
import { QRScanner } from '../components/QRScanner';
import { InstallShortcutButton } from '../components/InstallShortcutButton';

export function ReceptionPage() {
  const [searchDial, setSearchDial] = useState('+52');
  const [searchLocalPhone, setSearchLocalPhone] = useState('');
  const [customer, setCustomer] = useState<LookedUpCustomer | null>(null);
  const [lookupError, setLookupError] = useState<string | null>(null);
  const [searching, setSearching] = useState(false);

  // Registro rápido de cliente en mostrador
  const [showRegister, setShowRegister] = useState(false);
  const [regName, setRegName] = useState('');
  const [regDial, setRegDial] = useState('+52');
  const [regLocalPhone, setRegLocalPhone] = useState('');
  const [regEmail, setRegEmail] = useState('');
  const [regPassword, setRegPassword] = useState('');
  const [regError, setRegError] = useState<string | null>(null);
  const [regBusy, setRegBusy] = useState(false);

  // Otorgar sello (Idempotency-Key persistente en reintentos de red)
  const stampKeyRef = useRef<string | null>(null);
  const [stampBusy, setStampBusy] = useState(false);
  const [stampResult, setStampResult] = useState<StampGrantResponse | null>(null);
  const [stampError, setStampError] = useState<string | null>(null);
  const [stampDailyLimitHit, setStampDailyLimitHit] = useState(false);

  // Validar y Redimir cupón
  const redeemKeyRef = useRef<string | null>(null);
  const [couponCode, setCouponCode] = useState('');
  const [orderAmountRaw, setOrderAmountRaw] = useState('');
  const [currency, setCurrency] = useState('MXN');
  const [preview, setPreview] = useState<CouponValidationResponse | null>(null);
  const [redemption, setRedemption] = useState<CouponRedemptionResponse | null>(null);
  const [couponError, setCouponError] = useState<string | null>(null);
  const [couponBusy, setCouponBusy] = useState(false);

  const resetCustomerActions = () => {
    stampKeyRef.current = null;
    redeemKeyRef.current = null;
    setStampResult(null);
    setStampError(null);
    setStampDailyLimitHit(false);
    setPreview(null);
    setRedemption(null);
    setCouponError(null);
  };

  const lookupCustomer = async (payload: { qr?: string; phone?: string }) => {
    setSearching(true);
    setLookupError(null);
    resetCustomerActions();
    try {
      const found = await apiRequest<LookedUpCustomer>('/api/v1/reception/customers/lookup', {
        method: 'POST',
        body: payload,
      });
      setCustomer(found);
    } catch (err) {
      setCustomer(null);
      setLookupError(friendlyErrorMessage(err, 'No encontramos a ningún cliente con esos datos.'));
    } finally {
      setSearching(false);
    }
  };

  const handlePhoneSearch = (e: FormEvent) => {
    e.preventDefault();
    const fullPhone = buildE164Phone(searchDial, searchLocalPhone);
    if (!fullPhone || searchLocalPhone.replace(/\D/g, '').length < 7) {
      setLookupError('Ingresa el número de teléfono del cliente (sin lada) para buscarlo.');
      return;
    }
    void lookupCustomer({ phone: fullPhone });
  };

  const handleRegisterCustomer = async (e: FormEvent) => {
    e.preventDefault();
    setRegError(null);
    const fullPhone = buildE164Phone(regDial, regLocalPhone);
    if (!fullPhone || regLocalPhone.replace(/\D/g, '').length < 7) {
      setRegError('Ingresa un número de teléfono válido.');
      return;
    }

    setRegBusy(true);
    try {
      const created = await apiRequest<LookedUpCustomer>('/api/v1/reception/customers', {
        method: 'POST',
        body: { name: regName, phone: fullPhone, email: regEmail, password: regPassword },
      });
      setCustomer(created);
      resetCustomerActions();
      setShowRegister(false);
      setRegName('');
      setRegLocalPhone('');
      setRegEmail('');
      setRegPassword('');
    } catch (err) {
      setRegError(friendlyErrorMessage(err, 'No se pudo registrar al cliente.'));
    } finally {
      setRegBusy(false);
    }
  };

  const handleGrantStamp = async () => {
    if (!customer) return;
    setStampError(null);
    setStampBusy(true);
    if (!stampKeyRef.current) {
      stampKeyRef.current = crypto.randomUUID();
    }
    try {
      const res = await apiRequest<StampGrantResponse>('/api/v1/reception/stamps', {
        method: 'POST',
        idempotencyKey: stampKeyRef.current,
        body: { customer_id: customer.id },
      });
      setStampResult(res);
      stampKeyRef.current = null;
    } catch (err) {
      if (err instanceof ApiError) {
        setStampError(friendlyErrorMessage(err));
        if (err.code === 'STAMP_DAILY_LIMIT_REACHED') {
          setStampDailyLimitHit(true);
        }
        if (err.status >= 400 && err.status < 500) {
          stampKeyRef.current = null;
        }
      } else {
        setStampError('Error de conexión. Puedes reintentar de forma segura sin duplicar sellos.');
      }
    } finally {
      setStampBusy(false);
    }
  };

  const parseOrderCentsOptional = (): number | null => {
    if (!orderAmountRaw.trim()) return 0;
    return parseMoneyToCents(orderAmountRaw);
  };

  const handleValidateCoupon = async (e: FormEvent) => {
    e.preventDefault();
    if (!customer) return;
    setCouponError(null);
    setPreview(null);
    setRedemption(null);
    redeemKeyRef.current = null;

    const orderCents = parseOrderCentsOptional();
    if (orderCents === null) {
      setCouponError('Ingresa un monto de compra válido (ejemplo: 150 o 150.50).');
      return;
    }

    setCouponBusy(true);
    try {
      const res = await apiRequest<CouponValidationResponse>('/api/v1/reception/coupons/validate', {
        method: 'POST',
        body: {
          code: couponCode,
          customer_id: customer.id,
          order_amount: orderCents,
          currency: currency.toUpperCase(),
        },
      });
      setPreview(res);
    } catch (err) {
      setCouponError(friendlyErrorMessage(err, 'El cupón no se puede aplicar a esta compra.'));
    } finally {
      setCouponBusy(false);
    }
  };

  const handleRedeemCoupon = async () => {
    if (!customer) return;
    setCouponError(null);
    const orderCents = parseOrderCentsOptional();
    if (orderCents === null) {
      setCouponError('Monto de compra inválido.');
      return;
    }

    if (!redeemKeyRef.current) {
      redeemKeyRef.current = crypto.randomUUID();
    }
    setCouponBusy(true);
    try {
      const res = await apiRequest<CouponRedemptionResponse>('/api/v1/reception/coupons/redeem', {
        method: 'POST',
        idempotencyKey: redeemKeyRef.current,
        body: {
          code: couponCode,
          customer_id: customer.id,
          order_amount: orderCents,
          currency: currency.toUpperCase(),
        },
      });
      setRedemption(res);
      setPreview(null);
      redeemKeyRef.current = null;
    } catch (err) {
      if (err instanceof ApiError) {
        setCouponError(friendlyErrorMessage(err));
        if (err.status >= 400 && err.status < 500) {
          redeemKeyRef.current = null;
        }
      } else {
        setCouponError('Error de conexión. Puedes reintentar sin riesgo de doble redención.');
      }
    } finally {
      setCouponBusy(false);
    }
  };

  return (
    <main className="mx-auto max-w-4xl space-y-6 px-4 py-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Panel de Recepción</h1>
          <p className="text-sm text-slate-500">Escanea el QR del cliente o búscalo por su celular para sellos y canjes</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <InstallShortcutButton variant="compact" />
          <button
            type="button"
            onClick={() => setShowRegister((v) => !v)}
            className="inline-flex min-h-[44px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-4 py-2 text-sm font-semibold text-slate-800 transition-colors hover:bg-slate-50 cursor-pointer"
          >
            <UserPlus className="h-4 w-4" />
            {showRegister ? 'Cerrar alta' : 'Alta rápida cliente'}
          </button>
        </div>
      </div>

      {/* Alta rápida de cliente en mostrador (RF04) */}
      {showRegister && (
        <section className="rounded-2xl border border-indigo-200 bg-indigo-50/40 p-5 space-y-4">
          <h2 className="font-bold text-slate-900">Registrar cliente nuevo en mostrador</h2>
          {regError && (
            <div role="alert" className="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-800">
              {regError}
            </div>
          )}
          <form onSubmit={handleRegisterCustomer} className="grid gap-4 sm:grid-cols-2">
            <div>
              <label htmlFor="rec-reg-name" className="mb-1.5 block text-sm font-medium text-slate-700">
                Nombre del cliente
              </label>
              <input
                id="rec-reg-name"
                required
                placeholder="Ej. María López"
                value={regName}
                onChange={(e) => setRegName(e.target.value)}
                className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <PhoneInput
              label="Teléfono del cliente"
              countryCode={regDial}
              localNumber={regLocalPhone}
              onCountryChange={setRegDial}
              onLocalNumberChange={setRegLocalPhone}
            />

            <div>
              <label htmlFor="rec-reg-email" className="mb-1.5 block text-sm font-medium text-slate-700">
                Correo <span className="font-normal text-slate-400">(opcional)</span>
              </label>
              <input
                id="rec-reg-email"
                type="email"
                placeholder="maria@correo.com"
                value={regEmail}
                onChange={(e) => setRegEmail(e.target.value)}
                className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-base sm:text-sm"
              />
            </div>

            <PasswordInput
              id="rec-reg-pw"
              label="Contraseña inicial (mín. 8 caracteres)"
              value={regPassword}
              onChange={setRegPassword}
              placeholder="Para acceder a su tarjeta QR"
              autoComplete="new-password"
            />

            <button
              type="submit"
              disabled={regBusy}
              className="sm:col-span-2 min-h-[46px] rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
            >
              {regBusy ? 'Registrando...' : 'Registrar y seleccionar cliente'}
            </button>
          </form>
        </section>
      )}

      {/* Identificación del Cliente: QR + Fallback Teléfono con Picker de Lada */}
      <section className="grid gap-6 rounded-2xl border border-slate-200 bg-white p-5 shadow-xs md:grid-cols-2">
        <QRScanner onScan={(qr) => void lookupCustomer({ qr })} />

        <div className="flex flex-col justify-between border-t border-slate-100 pt-4 md:border-l md:border-t-0 md:pl-6 md:pt-0">
          <form onSubmit={handlePhoneSearch} className="space-y-3">
            <PhoneInput
              label="O buscar por número de celular"
              helperText="Selecciona el país y escribe solo los dígitos locales."
              countryCode={searchDial}
              localNumber={searchLocalPhone}
              onCountryChange={setSearchDial}
              onLocalNumberChange={setSearchLocalPhone}
            />
            <button
              type="submit"
              disabled={searching}
              className="inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
            >
              <Search className="h-4 w-4" />
              {searching ? 'Buscando...' : 'Buscar cliente'}
            </button>
          </form>

          {lookupError && (
            <div role="alert" className="mt-3 rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-800">
              {lookupError}
            </div>
          )}
        </div>
      </section>

      {/* Acciones sobre el cliente identificado */}
      {customer && (
        <div className="space-y-6">
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-emerald-200 bg-emerald-50 p-5">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-emerald-700">Cliente identificado</p>
              <h2 className="text-xl font-bold text-slate-900">{customer.name}</h2>
              <p className="text-sm text-slate-600">{customer.phone}</p>
            </div>
            <button
              type="button"
              disabled={stampBusy || stampResult !== null || stampDailyLimitHit}
              onClick={handleGrantStamp}
              className={`inline-flex min-h-[48px] items-center gap-2 rounded-xl px-5 py-3 text-sm font-bold shadow-xs transition-colors ${
                stampResult !== null || stampDailyLimitHit
                  ? 'cursor-not-allowed bg-slate-200 text-slate-600'
                  : 'cursor-pointer bg-emerald-600 text-white hover:bg-emerald-700 disabled:opacity-50'
              }`}
            >
              {stampResult !== null ? (
                <>
                  <CheckCircle2 className="h-5 w-5 text-emerald-700" />
                  <span>Sello ya registrado</span>
                </>
              ) : stampDailyLimitHit ? (
                <>
                  <Stamp className="h-5 w-5 text-slate-500" />
                  <span>Límite diario alcanzado</span>
                </>
              ) : (
                <>
                  <Stamp className="h-5 w-5" />
                  <span>{stampBusy ? 'Registrando sello...' : '+1 Sello de Visita'}</span>
                </>
              )}
            </button>
          </div>

          {stampError && (
            <div role="alert" className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-800">
              {stampError}
            </div>
          )}

          {stampResult && (
            <div className="rounded-2xl border border-indigo-200 bg-white p-5 shadow-xs space-y-2">
              <div className="flex items-center gap-2 font-bold text-emerald-700">
                <CheckCircle2 className="h-5 w-5" />
                <span>Sello registrado ({stampResult.active_stamps} / {stampResult.stamps_goal})</span>
              </div>
              {stampResult.reward_coupon && (
                <div className="mt-3 flex items-center gap-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-amber-900">
                  <Gift className="h-6 w-6 shrink-0 text-amber-600" />
                  <div>
                    <p className="font-bold">¡Meta alcanzada! Cupón premio emitido</p>
                    <p className="text-sm">
                      Código: <span className="font-mono font-bold">{stampResult.reward_coupon.code}</span>
                      {stampResult.reward_coupon.reward_title && ` · ${stampResult.reward_coupon.reward_title}`}
                    </p>
                  </div>
                </div>
              )}
            </div>
          )}

          {/* Validar y Confirmar Redención de Cupón (RF08, RF09) */}
          <section className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs space-y-4">
            <h3 className="flex items-center gap-2 text-lg font-bold text-slate-900">
              <Ticket className="h-5 w-5 text-indigo-600" />
              Validar y Redimir Cupón
            </h3>

            {couponError && (
              <div role="alert" className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
                {couponError}
              </div>
            )}

            <form onSubmit={handleValidateCoupon} className="grid gap-3 sm:grid-cols-4">
              <div className="sm:col-span-2">
                <label htmlFor="rec-cpn-code" className="mb-1 block text-xs font-medium text-slate-700">
                  Código del cupón
                </label>
                <input
                  id="rec-cpn-code"
                  required
                  value={couponCode}
                  onChange={(e) => {
                    setCouponCode(e.target.value.toUpperCase());
                    setPreview(null);
                    redeemKeyRef.current = null;
                  }}
                  placeholder="Ej. VERANO20"
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm font-mono uppercase"
                />
              </div>

              <div>
                <label htmlFor="rec-cpn-amount" className="mb-1 block text-xs font-medium text-slate-700">
                  Monto de compra
                </label>
                <input
                  id="rec-cpn-amount"
                  inputMode="decimal"
                  value={orderAmountRaw}
                  onChange={(e) => {
                    setOrderAmountRaw(e.target.value);
                    setPreview(null);
                  }}
                  placeholder="Ej. 250.00"
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>

              <CurrencySelect
                id="rec-cpn-curr"
                label="Moneda"
                value={currency}
                onChange={setCurrency}
                compact
              />

              <button
                type="submit"
                disabled={couponBusy}
                className="sm:col-span-4 min-h-[46px] rounded-xl bg-slate-900 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
              >
                {couponBusy ? 'Validando...' : 'Validar cupón (ver descuento antes de canjear)'}
              </button>
            </form>

            {preview && (
              <div className="rounded-xl border border-indigo-200 bg-indigo-50 p-4 space-y-3">
                <p className="text-sm font-bold text-indigo-900">Cupón válido — Vista previa</p>
                {preview.reward_title ? (
                  <p className="text-base font-semibold text-indigo-800">Recompensa: {preview.reward_title}</p>
                ) : (
                  <div className="grid grid-cols-3 gap-2 text-sm">
                    <div>
                      <span className="text-slate-500">Compra:</span>
                      <p className="font-semibold">{formatCents(preview.order_amount, preview.currency)}</p>
                    </div>
                    <div>
                      <span className="text-slate-500">Descuento:</span>
                      <p className="font-bold text-emerald-700">-{formatCents(preview.discount_amount, preview.currency)}</p>
                    </div>
                    <div>
                      <span className="text-slate-500">Total final:</span>
                      <p className="font-bold text-slate-900">{formatCents(preview.final_amount, preview.currency)}</p>
                    </div>
                  </div>
                )}
                <button
                  type="button"
                  disabled={couponBusy}
                  onClick={handleRedeemCoupon}
                  className="min-h-[46px] w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-bold text-white transition-colors hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
                >
                  {couponBusy ? 'Confirmando redención...' : 'Confirmar Redención Física'}
                </button>
              </div>
            )}

            {redemption && (
              <div className="rounded-xl border border-emerald-300 bg-emerald-50 p-4 text-sm text-emerald-900 space-y-1">
                <p className="flex items-center gap-1.5 font-bold">
                  <CheckCircle2 className="h-5 w-5 text-emerald-600" />
                  Redención confirmada exitosamente
                </p>
                <p>
                  Descuento aplicado: {formatCents(redemption.discount_amount, redemption.currency)} · Total:{' '}
                  {formatCents(redemption.final_amount, redemption.currency)}
                </p>
                <p className="text-xs text-emerald-700">Fecha: {formatDateTimeLocal(redemption.redeemed_at)}</p>
              </div>
            )}
          </section>
        </div>
      )}
    </main>
  );
}
