import { useCallback, useEffect, useState, type ChangeEvent, type FormEvent } from 'react';
import { Ban, BarChart3, Image as ImageIcon, MapPin, Stamp, Ticket, Trash2, Upload, Users } from 'lucide-react';
import {
  apiRequest,
  deleteBusinessAsset,
  getBusinessProfile,
  updateBusinessProfile,
  uploadBusinessAsset,
  type AdminCouponItem,
  type BusinessSummaryResponse,
  type StaffMember,
} from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { formatCents, formatDateTimeLocal, parseMoneyToCents } from '../lib/money';
import { CurrencySelect } from '../components/CurrencySelect';
import { PasswordInput } from '../components/PasswordInput';
import { InstallShortcutButton } from '../components/InstallShortcutButton';

type Tab = 'summary' | 'loyalty' | 'coupons' | 'staff' | 'wallet';

export function AdminPage() {
  const [tab, setTab] = useState<Tab>('summary');
  const [feedback, setFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  // RF12: Summary
  const [summary, setSummary] = useState<BusinessSummaryResponse | null>(null);
  const [filterCode, setFilterCode] = useState('');
  const [offset, setOffset] = useState(0);

  // RF03: Staff
  const [staffList, setStaffList] = useState<StaffMember[]>([]);
  const [staffName, setStaffName] = useState('');
  const [staffEmail, setStaffEmail] = useState('');
  const [staffPassword, setStaffPassword] = useState('');

  // RF05: Loyalty program
  const [stampsGoal, setStampsGoal] = useState('8');
  const [rewardType, setRewardType] = useState<'FREE_REWARD' | 'PERCENTAGE' | 'FIXED_AMOUNT'>('FREE_REWARD');
  const [rewardTitle, setRewardTitle] = useState('Café americano gratis');
  const [rewardValue, setRewardValue] = useState('20');
  const [rewardCurrency, setRewardCurrency] = useState('MXN');
  const [rewardValidDays, setRewardValidDays] = useState('30');
  const [stampExpValue, setStampExpValue] = useState('');
  const [stampExpUnit, setStampExpUnit] = useState<'DAYS' | 'WEEKS' | 'MONTHS' | 'YEARS'>('MONTHS');
  const [maxPerDay, setMaxPerDay] = useState('1');

  // RF07 & RF10: Coupons
  const [cpnCode, setCpnCode] = useState('');
  const [cpnPublic, setCpnPublic] = useState(true);
  const [cpnType, setCpnType] = useState<'PERCENTAGE' | 'FIXED_AMOUNT' | 'FREE_REWARD'>('PERCENTAGE');
  const [cpnValue, setCpnValue] = useState('20');
  const [cpnCurrency, setCpnCurrency] = useState('MXN');
  const [cpnTitle, setCpnTitle] = useState('');
  const [cpnMinOrder, setCpnMinOrder] = useState('0');
  const [cpnMaxCap, setCpnMaxCap] = useState('');
  const [cpnMaxUses, setCpnMaxUses] = useState('50');
  const [cpnStarts, setCpnStarts] = useState(() => new Date().toISOString().slice(0, 16));
  const [cpnExpires, setCpnExpires] = useState(() => new Date(Date.now() + 30 * 86400_000).toISOString().slice(0, 16));
  const [couponsList, setCouponsList] = useState<AdminCouponItem[]>([]);
  const [revokeCode, setRevokeCode] = useState('');

  // RF14 & RF20: Business location, Wallet brand appearance & images
  const [bizLat, setBizLat] = useState('');
  const [bizLng, setBizLng] = useState('');
  const [bizAddress, setBizAddress] = useState('');
  const [bizRelevantText, setBizRelevantText] = useState('');
  const [bizBrandColor, setBizBrandColor] = useState('#0F766E');
  const [bizLogoURL, setBizLogoURL] = useState<string | null>(null);
  const [bizHeroURL, setBizHeroURL] = useState<string | null>(null);
  const [storageEnabled, setStorageEnabled] = useState(false);
  const [assetBusy, setAssetBusy] = useState<'logo' | 'hero' | null>(null);

  const isSafeAssetURL = (url: string | null): url is string => {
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
  };

  const loadBusinessProfile = useCallback(async () => {
    try {
      const p = await getBusinessProfile();
      setBizLat(p.latitude !== null ? String(p.latitude) : '');
      setBizLng(p.longitude !== null ? String(p.longitude) : '');
      setBizAddress(p.address ?? '');
      setBizRelevantText(p.relevant_text ?? '');
      setBizBrandColor(p.brand_color || '#0F766E');
      setBizLogoURL(p.logo_url ?? null);
      setBizHeroURL(p.hero_image_url ?? null);
      setStorageEnabled(Boolean(p.storage_enabled));
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No pudimos cargar la ubicación y marca del negocio.') });
    }
  }, []);

  const loadCoupons = useCallback(async () => {
    try {
      const data = await apiRequest<{ items: AdminCouponItem[] }>('/api/v1/admin/coupons');
      setCouponsList(data.items);
      const firstActive = data.items.find((c) => c.status === 'ACTIVE');
      setRevokeCode((prev) => {
        if (prev && data.items.some((c) => c.code === prev && c.status === 'ACTIVE')) {
          return prev;
        }
        return firstActive ? firstActive.code : '';
      });
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No pudimos cargar los cupones del negocio.') });
    }
  }, []);

  const loadSummary = useCallback(async (newOffset = offset, code = filterCode) => {
    try {
      const qs = new URLSearchParams({ limit: '20', offset: String(newOffset) });
      if (code.trim()) qs.set('code', code.trim());
      const data = await apiRequest<BusinessSummaryResponse>(`/api/v1/admin/summary?${qs.toString()}`);
      setSummary(data);
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No pudimos cargar el resumen de tu negocio.') });
    }
  }, [offset, filterCode]);

  const loadStaff = useCallback(async () => {
    try {
      const data = await apiRequest<{ items: StaffMember[] }>('/api/v1/admin/staff');
      setStaffList(data.items);
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No pudimos cargar el equipo de recepción.') });
    }
  }, []);

  useEffect(() => {
    if (tab === 'summary') void loadSummary();
    if (tab === 'coupons') void loadCoupons();
    if (tab === 'staff') void loadStaff();
    if (tab === 'wallet') void loadBusinessProfile();
  }, [tab, loadSummary, loadCoupons, loadStaff, loadBusinessProfile]);

  const handleSaveBusinessProfile = async (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    const hasLat = bizLat.trim() !== '';
    const hasLng = bizLng.trim() !== '';
    if (hasLat !== hasLng) {
      setFeedback({ kind: 'err', text: 'Ingresa tanto latitud como longitud, o deja ambos campos vacíos.' });
      return;
    }
    const lat = hasLat ? Number.parseFloat(bizLat) : null;
    const lng = hasLng ? Number.parseFloat(bizLng) : null;
    if ((lat !== null && Number.isNaN(lat)) || (lng !== null && Number.isNaN(lng))) {
      setFeedback({ kind: 'err', text: 'Coordenadas geográficas inválidas.' });
      return;
    }
    try {
      const saved = await updateBusinessProfile({
        latitude: lat,
        longitude: lng,
        address: bizAddress,
        relevant_text: bizRelevantText,
        brand_color: bizBrandColor.trim() ? bizBrandColor.trim() : null,
      });
      setBizBrandColor(saved.brand_color);
      setFeedback({ kind: 'ok', text: 'Ubicación y marca del pase Wallet actualizadas.' });
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo guardar la ubicación y marca.') });
    }
  };

  const handleUseMyLocation = () => {
    if (!navigator.geolocation) {
      setFeedback({ kind: 'err', text: 'Tu navegador no soporta geolocalización automática.' });
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setBizLat(pos.coords.latitude.toFixed(6));
        setBizLng(pos.coords.longitude.toFixed(6));
      },
      () => {
        setFeedback({ kind: 'err', text: 'No pudimos obtener tu ubicación actual. Ingrésala manualmente.' });
      },
    );
  };

  const handleUploadAsset = async (kind: 'logo' | 'hero', e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (file.type !== 'image/png' && file.type !== 'image/jpeg') {
      setFeedback({ kind: 'err', text: 'Formato no permitido. Sube únicamente una imagen PNG o JPEG.' });
      return;
    }
    if (file.size > 2 * 1024 * 1024) {
      setFeedback({ kind: 'err', text: 'La imagen supera el máximo permitido de 2 MB.' });
      return;
    }
    setFeedback(null);
    setAssetBusy(kind);
    try {
      const updated = await uploadBusinessAsset(kind, file);
      setBizLogoURL(updated.logo_url ?? null);
      setBizHeroURL(updated.hero_image_url ?? null);
      setStorageEnabled(Boolean(updated.storage_enabled));
      setFeedback({
        kind: 'ok',
        text: kind === 'logo'
          ? 'Logo optimizado y actualizado en tu pase Wallet y portal.'
          : 'Banner Hero optimizado y actualizado en tu pase de Google Wallet.',
      });
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo subir la imagen.') });
    } finally {
      setAssetBusy(null);
    }
  };

  const handleDeleteAsset = async (kind: 'logo' | 'hero') => {
    setFeedback(null);
    setAssetBusy(kind);
    try {
      const updated = await deleteBusinessAsset(kind);
      setBizLogoURL(updated.logo_url ?? null);
      setBizHeroURL(updated.hero_image_url ?? null);
      setFeedback({
        kind: 'ok',
        text: kind === 'logo' ? 'Logo eliminado correctamente.' : 'Banner Hero eliminado correctamente.',
      });
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo eliminar la imagen.') });
    } finally {
      setAssetBusy(null);
    }
  };

  const handleSaveLoyalty = async (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    let parsedRewardVal = Number.parseInt(rewardValue, 10) || 0;
    if (rewardType === 'FIXED_AMOUNT') {
      const cents = parseMoneyToCents(rewardValue);
      if (cents === null || cents <= 0) {
        setFeedback({ kind: 'err', text: 'Monto fijo de recompensa inválido.' });
        return;
      }
      parsedRewardVal = cents;
    }

    try {
      await apiRequest('/api/v1/admin/loyalty-program', {
        method: 'PUT',
        body: {
          stamps_goal: Number.parseInt(stampsGoal, 10),
          reward_type: rewardType,
          reward_value: parsedRewardVal,
          reward_currency: rewardCurrency.toUpperCase(),
          reward_title: rewardTitle,
          reward_valid_days: Number.parseInt(rewardValidDays, 10),
          stamp_exp_value: stampExpValue.trim() ? Number.parseInt(stampExpValue, 10) : null,
          stamp_exp_unit: stampExpValue.trim() ? stampExpUnit : '',
          max_stamps_per_day: maxPerDay.trim() ? Number.parseInt(maxPerDay, 10) : null,
        },
      });
      setFeedback({ kind: 'ok', text: 'Programa de sellos guardado correctamente.' });
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo guardar el programa de sellos.') });
    }
  };

  const handleCreateCoupon = async (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);

    let discountVal = Number.parseInt(cpnValue, 10) || 0;
    if (cpnType === 'FIXED_AMOUNT') {
      const cents = parseMoneyToCents(cpnValue);
      if (cents === null || cents <= 0) {
        setFeedback({ kind: 'err', text: 'Monto fijo inválido.' });
        return;
      }
      discountVal = cents;
    }

    const minCents = cpnMinOrder.trim() ? parseMoneyToCents(cpnMinOrder) : 0;
    if (minCents === null) {
      setFeedback({ kind: 'err', text: 'Monto mínimo inválido.' });
      return;
    }

    let maxCapCents: number | null = null;
    if (cpnMaxCap.trim()) {
      const parsed = parseMoneyToCents(cpnMaxCap);
      if (parsed === null || parsed <= 0) {
        setFeedback({ kind: 'err', text: 'Tope máximo inválido.' });
        return;
      }
      maxCapCents = parsed;
    }

    try {
      await apiRequest('/api/v1/admin/coupons', {
        method: 'POST',
        body: {
          code: cpnCode,
          is_public: cpnPublic,
          discount_type: cpnType,
          discount_value: discountVal,
          currency: cpnCurrency.toUpperCase(),
          reward_title: cpnTitle,
          min_order_amount: minCents,
          max_discount_amount: maxCapCents,
          max_uses: Number.parseInt(cpnMaxUses, 10),
          starts_at: new Date(cpnStarts).toISOString(),
          expires_at: new Date(cpnExpires).toISOString(),
        },
      });
      setFeedback({ kind: 'ok', text: `Cupón ${cpnCode.toUpperCase()} creado.` });
      setCpnCode('');
      void loadCoupons();
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo crear el cupón.') });
    }
  };

  const handleRevokeCoupon = async (e: FormEvent) => {
    e.preventDefault();
    if (!revokeCode.trim()) return;
    setFeedback(null);
    try {
      await apiRequest(`/api/v1/admin/coupons/${encodeURIComponent(revokeCode.trim().toUpperCase())}/revoke`, {
        method: 'POST',
      });
      setFeedback({ kind: 'ok', text: `Cupón ${revokeCode.toUpperCase()} revocado.` });
      void loadCoupons();
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo revocar el cupón.') });
    }
  };

  const handleCreateStaff = async (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    try {
      await apiRequest('/api/v1/admin/staff', {
        method: 'POST',
        body: { name: staffName, email: staffEmail, password: staffPassword },
      });
      setFeedback({ kind: 'ok', text: 'Cuenta de Recepción creada.' });
      setStaffName('');
      setStaffEmail('');
      setStaffPassword('');
      void loadStaff();
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo crear la cuenta de Recepción.') });
    }
  };

  const handleToggleStaff = async (member: StaffMember) => {
    setFeedback(null);
    try {
      await apiRequest(`/api/v1/admin/staff/${member.id}/status`, {
        method: 'PATCH',
        body: { active: member.status !== 'ACTIVE' },
      });
      setFeedback({ kind: 'ok', text: `Estado de ${member.name} actualizado.` });
      void loadStaff();
    } catch (err) {
      setFeedback({ kind: 'err', text: friendlyErrorMessage(err, 'No se pudo actualizar el estado de la cuenta.') });
    }
  };

  return (
    <main className="mx-auto max-w-6xl space-y-6 px-4 py-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Panel de Administrador</h1>
          <p className="text-sm text-slate-500">Gestiona tu programa de sellos, cupones, equipo de recepción y métricas</p>
        </div>
        <InstallShortcutButton variant="compact" />
      </div>

      {/* Tabs */}
      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-3">
        {[
          { id: 'summary', label: 'Resumen e Historial', icon: BarChart3 },
          { id: 'loyalty', label: 'Programa de Sellos', icon: Stamp },
          { id: 'coupons', label: 'Cupones', icon: Ticket },
          { id: 'wallet', label: 'Ubicación y Wallet', icon: MapPin },
          { id: 'staff', label: 'Equipo Recepción', icon: Users },
        ].map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            type="button"
            onClick={() => {
              setTab(id as Tab);
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition cursor-pointer ${
              tab === id ? 'bg-indigo-600 text-white' : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
            }`}
          >
            <Icon className="h-4 w-4" />
            {label}
          </button>
        ))}
      </div>

      {feedback && (
        <div
          className={`rounded-xl border px-4 py-3 text-sm ${
            feedback.kind === 'ok'
              ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
              : 'border-red-200 bg-red-50 text-red-700'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* TAB: RESUMEN (RF12) */}
      {tab === 'summary' && summary && (
        <div className="space-y-6">
          <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
            {[
              { label: 'Sellos otorgados', value: summary.metrics.total_stamps_granted },
              { label: 'Cupones creados', value: summary.metrics.total_coupons },
              { label: 'Cupones activos', value: summary.metrics.active_coupons },
              { label: 'Total redenciones', value: summary.metrics.total_redemptions },
            ].map((m) => (
              <div key={m.label} className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
                <p className="text-xs font-medium text-slate-500">{m.label}</p>
                <p className="mt-2 text-3xl font-bold text-slate-900">{m.value}</p>
              </div>
            ))}
          </div>

          <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="font-bold text-slate-900">Historial de redenciones</h2>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  setOffset(0);
                  void loadSummary(0, filterCode);
                }}
                className="flex gap-2"
              >
                <input
                  value={filterCode}
                  onChange={(e) => setFilterCode(e.target.value.toUpperCase())}
                  placeholder="Filtrar por código"
                  className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-mono uppercase"
                />
                <button
                  type="submit"
                  className="rounded-lg bg-slate-900 px-3 py-1.5 text-sm font-medium text-white cursor-pointer"
                >
                  Filtrar
                </button>
              </form>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-slate-200 text-xs uppercase text-slate-500">
                  <tr>
                    <th className="py-2 pr-4">Código</th>
                    <th className="py-2 pr-4">Cliente</th>
                    <th className="py-2 pr-4">Recepción</th>
                    <th className="py-2 pr-4">Descuento</th>
                    <th className="py-2">Fecha</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {summary.items.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="py-6 text-center text-slate-500">
                        Sin redenciones registradas aún.
                      </td>
                    </tr>
                  ) : (
                    summary.items.map((item) => (
                      <tr key={item.ID}>
                        <td className="py-2.5 pr-4 font-mono font-semibold text-indigo-700">{item.CouponCode}</td>
                        <td className="py-2.5 pr-4">{item.CustomerName} ({item.CustomerPhone})</td>
                        <td className="py-2.5 pr-4">{item.StaffName}</td>
                        <td className="py-2.5 pr-4 font-medium text-emerald-700">
                          {item.DiscountAmount > 0 ? formatCents(item.DiscountAmount, item.Currency) : 'Recompensa'}
                        </td>
                        <td className="py-2.5 text-slate-500">{formatDateTimeLocal(item.RedeemedAt)}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            <div className="flex items-center justify-between text-xs text-slate-500">
              <span>Total: {summary.pagination.total}</span>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={offset === 0}
                  onClick={() => {
                    const next = Math.max(0, offset - 20);
                    setOffset(next);
                    void loadSummary(next, filterCode);
                  }}
                  className="rounded-lg border border-slate-200 px-3 py-1 disabled:opacity-40 cursor-pointer"
                >
                  Anterior
                </button>
                <button
                  type="button"
                  disabled={offset + 20 >= summary.pagination.total}
                  onClick={() => {
                    const next = offset + 20;
                    setOffset(next);
                    void loadSummary(next, filterCode);
                  }}
                  className="rounded-lg border border-slate-200 px-3 py-1 disabled:opacity-40 cursor-pointer"
                >
                  Siguiente
                </button>
              </div>
            </div>
          </section>
        </div>
      )}

      {/* TAB: PROGRAMA DE SELLOS (RF05) */}
      {tab === 'loyalty' && (
        <form onSubmit={handleSaveLoyalty} className="max-w-2xl space-y-4 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
          <h2 className="text-lg font-bold text-slate-900">Configurar Programa de Sellos</h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700">Meta de sellos</label>
              <input type="number" min={1} required value={stampsGoal} onChange={(e) => setStampsGoal(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
            </div>
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700">Vigencia del cupón premio (días)</label>
              <input type="number" min={1} required value={rewardValidDays} onChange={(e) => setRewardValidDays(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
            </div>
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700">Tipo de recompensa</label>
              <select value={rewardType} onChange={(e) => setRewardType(e.target.value as typeof rewardType)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm">
                <option value="FREE_REWARD">Producto / Servicio gratis</option>
                <option value="PERCENTAGE">Porcentaje (%)</option>
                <option value="FIXED_AMOUNT">Monto fijo</option>
              </select>
            </div>
            {rewardType === 'FREE_REWARD' ? (
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Descripción del premio</label>
                <input required value={rewardTitle} onChange={(e) => setRewardTitle(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
              </div>
            ) : (
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">
                  {rewardType === 'PERCENTAGE' ? 'Porcentaje (1-100)' : 'Monto fijo (ej. 50.00)'}
                </label>
                <input required value={rewardValue} onChange={(e) => setRewardValue(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
              </div>
            )}
            {rewardType === 'FIXED_AMOUNT' && (
              <CurrencySelect
                id="loyalty-reward-currency"
                label="Moneda"
                value={rewardCurrency}
                onChange={setRewardCurrency}
              />
            )}
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700">Máximo sellos por día (opcional)</label>
              <input type="number" min={1} value={maxPerDay} onChange={(e) => setMaxPerDay(e.target.value)} placeholder="Sin límite" className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
            </div>
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700">Vigencia de sellos (vacío = sin caducidad)</label>
              <div className="flex gap-2">
                <input type="number" min={1} value={stampExpValue} onChange={(e) => setStampExpValue(e.target.value)} placeholder="Ej. 3" className="w-24 rounded-xl border border-slate-300 px-3 py-2 text-sm" />
                <select value={stampExpUnit} onChange={(e) => setStampExpUnit(e.target.value as typeof stampExpUnit)} className="flex-1 rounded-xl border border-slate-300 px-3 py-2 text-sm">
                  <option value="DAYS">Días</option>
                  <option value="WEEKS">Semanas</option>
                  <option value="MONTHS">Meses</option>
                  <option value="YEARS">Años</option>
                </select>
              </div>
            </div>
          </div>
          <button type="submit" className="rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 cursor-pointer">
            Guardar configuración
          </button>
        </form>
      )}

      {/* TAB: CUPONES (RF07, RF10) */}
      {tab === 'coupons' && (
        <div className="grid gap-6 lg:grid-cols-3">
          <form onSubmit={handleCreateCoupon} className="lg:col-span-2 space-y-4 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
            <h2 className="text-lg font-bold text-slate-900">Crear Cupón de Campaña</h2>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Código</label>
                <input required value={cpnCode} onChange={(e) => setCpnCode(e.target.value.toUpperCase())} placeholder="VERANO20" className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm font-mono uppercase" />
              </div>
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Tipo de beneficio</label>
                <select value={cpnType} onChange={(e) => setCpnType(e.target.value as typeof cpnType)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm">
                  <option value="PERCENTAGE">Porcentaje (%)</option>
                  <option value="FIXED_AMOUNT">Monto fijo</option>
                  <option value="FREE_REWARD">Recompensa / Promoción</option>
                </select>
              </div>
              {cpnType === 'FREE_REWARD' ? (
                <div className="sm:col-span-2">
                  <label className="mb-1 block text-sm font-medium text-slate-700">Descripción de la promoción</label>
                  <input required value={cpnTitle} onChange={(e) => setCpnTitle(e.target.value)} placeholder="2x1 en bebidas frías" className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
                </div>
              ) : (
                <>
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700">{cpnType === 'PERCENTAGE' ? 'Porcentaje (1-100)' : 'Monto fijo (ej. 50.00)'}</label>
                    <input required value={cpnValue} onChange={(e) => setCpnValue(e.target.value)} className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
                  </div>
                  <CurrencySelect
                    id="cpn-currency"
                    label="Moneda"
                    value={cpnCurrency}
                    onChange={setCpnCurrency}
                  />
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700">Compra mínima (opcional)</label>
                    <input value={cpnMinOrder} onChange={(e) => setCpnMinOrder(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
                  </div>
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700">Tope de descuento (opcional)</label>
                    <input value={cpnMaxCap} onChange={(e) => setCpnMaxCap(e.target.value)} placeholder="Sin tope" className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
                  </div>
                </>
              )}
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Usos máximos globales</label>
                <input type="number" min={1} required value={cpnMaxUses} onChange={(e) => setCpnMaxUses(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
              </div>
              <div className="flex items-center gap-2 pt-6">
                <input id="cpn-public" type="checkbox" checked={cpnPublic} onChange={(e) => setCpnPublic(e.target.checked)} className="h-4 w-4 rounded" />
                <label htmlFor="cpn-public" className="text-sm text-slate-700">Visible para mis clientes en Kupo</label>
              </div>
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Inicio vigencia</label>
                <input type="datetime-local" required value={cpnStarts} onChange={(e) => setCpnStarts(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm" />
              </div>
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700">Fin vigencia</label>
                <input type="datetime-local" required value={cpnExpires} onChange={(e) => setCpnExpires(e.target.value)} className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm" />
              </div>
            </div>
            <button type="submit" className="rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 cursor-pointer">
              Crear cupón
            </button>
          </form>

          <form onSubmit={handleRevokeCoupon} className="h-fit space-y-4 rounded-2xl border border-red-200 bg-white p-6 shadow-xs">
            <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
              <Ban className="h-5 w-5 text-red-600" />
              Revocar Cupón
            </h2>
            <p className="text-xs text-slate-500">
              Selecciona un cupón activo para desactivarlo de forma permanente conservando su historial de auditoría.
            </p>
            {couponsList.filter((c) => c.status === 'ACTIVE').length === 0 ? (
              <p className="rounded-xl border border-dashed border-slate-200 bg-slate-50 px-3.5 py-3 text-xs text-slate-500">
                No tienes cupones activos disponibles para revocar.
              </p>
            ) : (
              <div>
                <label htmlFor="adm-revoke-select" className="mb-1.5 block text-sm font-medium text-slate-700">
                  Cupón activo
                </label>
                <select
                  id="adm-revoke-select"
                  required
                  value={revokeCode}
                  onChange={(e) => setRevokeCode(e.target.value)}
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm font-mono cursor-pointer"
                >
                  {couponsList
                    .filter((c) => c.status === 'ACTIVE')
                    .map((c) => (
                      <option key={c.id} value={c.code}>
                        {c.code} ({c.used_count}/{c.max_uses} usos)
                      </option>
                    ))}
                </select>
              </div>
            )}
            <button
              type="submit"
              disabled={!revokeCode}
              className="min-h-[44px] w-full rounded-xl bg-red-600 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-red-700 disabled:opacity-40 cursor-pointer"
            >
              Revocar cupón seleccionado
            </button>
          </form>

          {/* Listado de cupones del negocio */}
          <div className="lg:col-span-3 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs space-y-4">
            <h2 className="text-lg font-bold text-slate-900">Cupones creados en tu negocio</h2>
            {couponsList.length === 0 ? (
              <p className="text-sm text-slate-500">Aún no has creado cupones.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-slate-200 text-xs uppercase text-slate-500">
                    <tr>
                      <th className="py-2 pr-4">Código</th>
                      <th className="py-2 pr-4">Beneficio</th>
                      <th className="py-2 pr-4">Usos</th>
                      <th className="py-2 pr-4">Vencimiento</th>
                      <th className="py-2">Estado</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {couponsList.map((c) => (
                      <tr key={c.id}>
                        <td className="py-2.5 pr-4 font-mono font-semibold text-indigo-700">
                          {c.code}
                          {c.is_personal && (
                            <span className="ml-2 rounded-full bg-emerald-50 px-2 py-0.5 font-sans text-[11px] font-medium text-emerald-700">
                              Lealtad
                            </span>
                          )}
                        </td>
                        <td className="py-2.5 pr-4">
                          {c.discount_type === 'PERCENTAGE' && `${c.discount_value}% OFF`}
                          {c.discount_type === 'FIXED_AMOUNT' && `${formatCents(c.discount_value, c.currency)} OFF`}
                          {c.discount_type === 'FREE_REWARD' && c.reward_title}
                        </td>
                        <td className="py-2.5 pr-4">{c.used_count} / {c.max_uses}</td>
                        <td className="py-2.5 pr-4 text-slate-500">{formatDateTimeLocal(c.expires_at)}</td>
                        <td className="py-2.5">
                          <span
                            className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                              c.status === 'ACTIVE'
                                ? 'bg-emerald-100 text-emerald-800'
                                : 'bg-slate-200 text-slate-600'
                            }`}
                          >
                            {c.status === 'ACTIVE' ? 'Activo' : 'Revocado'}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      )}

      {/* TAB: UBICACIÓN Y PASE WALLET (RF14 & RF20) */}
      {tab === 'wallet' && (
        <div className="grid gap-6 lg:grid-cols-2">
          <form onSubmit={handleSaveBusinessProfile} className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
            <div>
              <h2 className="text-lg font-bold text-slate-900">Ubicación Principal y Apariencia Wallet</h2>
              <p className="mt-1 text-xs text-slate-500">
                Configura las coordenadas de tu local para activar notificaciones nativas cuando tus clientes pasen cerca y personaliza el color del pase.
              </p>
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="adm-biz-lat" className="mb-1 block text-sm font-medium text-slate-700">Latitud (WGS 84)</label>
                <input
                  id="adm-biz-lat"
                  type="text"
                  inputMode="decimal"
                  placeholder="Ej. 20.967370"
                  value={bizLat}
                  onChange={(e) => setBizLat(e.target.value)}
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
              <div>
                <label htmlFor="adm-biz-lng" className="mb-1 block text-sm font-medium text-slate-700">Longitud (WGS 84)</label>
                <input
                  id="adm-biz-lng"
                  type="text"
                  inputMode="decimal"
                  placeholder="Ej. -89.592586"
                  value={bizLng}
                  onChange={(e) => setBizLng(e.target.value)}
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
            </div>

            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={handleUseMyLocation}
                className="inline-flex min-h-[40px] items-center gap-2 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 cursor-pointer"
              >
                <MapPin className="h-4 w-4 text-indigo-600" />
                Usar ubicación actual del navegador
              </button>
              {(bizLat || bizLng) && (
                <button
                  type="button"
                  onClick={() => {
                    setBizLat('');
                    setBizLng('');
                  }}
                  className="inline-flex min-h-[40px] items-center rounded-xl border border-red-200 bg-red-50 px-3.5 py-2 text-xs font-semibold text-red-700 hover:bg-red-100 cursor-pointer"
                >
                  Quitar coordenadas (desactivar geofencing)
                </button>
              )}
            </div>

            <div>
              <label htmlFor="adm-biz-addr" className="mb-1 block text-sm font-medium text-slate-700">Dirección visible en el reverso (máx. 200 caracteres)</label>
              <input
                id="adm-biz-addr"
                maxLength={200}
                placeholder="Ej. Calle 60 #123, Centro, Mérida"
                value={bizAddress}
                onChange={(e) => setBizAddress(e.target.value)}
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
              />
            </div>

            <div>
              <label htmlFor="adm-biz-rel" className="mb-1 block text-sm font-medium text-slate-700">Mensaje de cercanía en pantalla de bloqueo (máx. 120 caracteres)</label>
              <input
                id="adm-biz-rel"
                maxLength={120}
                placeholder="¡Estás cerca! Muestra tu tarjeta Kupo para sumar sellos"
                value={bizRelevantText}
                onChange={(e) => setBizRelevantText(e.target.value)}
                className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
              />
            </div>

            <div className="flex flex-wrap items-end gap-4">
              <div>
                <label htmlFor="adm-biz-color" className="mb-1 block text-sm font-medium text-slate-700">Color de marca del pase (#RRGGBB)</label>
                <div className="flex items-center gap-2">
                  <input
                    id="adm-biz-color"
                    type="color"
                    value={/^#[0-9A-Fa-f]{6}$/.test(bizBrandColor) ? bizBrandColor : '#0F766E'}
                    onChange={(e) => setBizBrandColor(e.target.value.toUpperCase())}
                    className="h-11 w-14 cursor-pointer rounded-lg border border-slate-300 bg-white p-1"
                  />
                  <input
                    type="text"
                    aria-label="Código hexadecimal del color de marca"
                    value={bizBrandColor}
                    onChange={(e) => setBizBrandColor(e.target.value.toUpperCase())}
                    placeholder="#0F766E"
                    className="min-h-[44px] w-32 rounded-xl border border-slate-300 px-3 py-2 font-mono text-sm"
                  />
                </div>
              </div>
            </div>

            <button type="submit" className="min-h-[44px] rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 cursor-pointer">
              Guardar ubicación y apariencia
            </button>
          </form>

          {/* RF20: Imágenes de Marca (Logo y Banner Hero) */}
          <section className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs h-fit">
            <div>
              <h2 className="flex items-center gap-2 text-lg font-bold text-slate-900">
                <ImageIcon className="h-5 w-5 text-indigo-600" />
                Imágenes del Pase y Portal
              </h2>
              <p className="mt-1 text-xs text-slate-500">
                Sube el logo y el banner de tu negocio (PNG o JPEG, máx. 2 MB). Kupo los comprime, elimina metadatos y los sirve con caché inmutable para carga instantánea.
              </p>
            </div>

            {!storageEnabled && (
              <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-900">
                El almacenamiento de imágenes (S3 / Cloudflare R2) aún no está configurado en el servidor. Cuando se habilite, podrás subir tu logo y banner aquí.
              </div>
            )}

            {/* Logo */}
            <div className="space-y-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <h3 className="text-sm font-bold text-slate-900">Logo del negocio</h3>
                  <p className="text-xs text-slate-500">Formato cuadrado (se optimiza a máx. 660 × 660 px). Se muestra en Google Wallet y en Mis Sellos.</p>
                </div>
                {isSafeAssetURL(bizLogoURL) ? (
                  <img
                    src={bizLogoURL}
                    alt="Logo del negocio"
                    referrerPolicy="no-referrer"
                    className="h-16 w-16 shrink-0 rounded-xl border border-slate-200 bg-white object-contain p-1"
                  />
                ) : (
                  <div className="flex h-16 w-16 shrink-0 items-center justify-center rounded-xl border border-dashed border-slate-300 bg-white text-xs text-slate-400">
                    Sin logo
                  </div>
                )}
              </div>

              <div className="flex flex-wrap gap-2">
                <label
                  className={`inline-flex min-h-[40px] items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                    !storageEnabled || assetBusy !== null
                      ? 'cursor-not-allowed bg-slate-200 text-slate-500'
                      : 'cursor-pointer bg-indigo-600 text-white hover:bg-indigo-700'
                  }`}
                >
                  <Upload className="h-4 w-4" />
                  <span>{assetBusy === 'logo' ? 'Optimizando y subiendo...' : bizLogoURL ? 'Cambiar logo' : 'Subir logo'}</span>
                  <input
                    type="file"
                    accept="image/png,image/jpeg"
                    disabled={!storageEnabled || assetBusy !== null}
                    onChange={(e) => void handleUploadAsset('logo', e)}
                    className="sr-only"
                  />
                </label>
                {bizLogoURL && (
                  <button
                    type="button"
                    disabled={!storageEnabled || assetBusy !== null}
                    onClick={() => void handleDeleteAsset('logo')}
                    className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs font-semibold text-red-700 hover:bg-red-100 disabled:opacity-50 cursor-pointer"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    Eliminar
                  </button>
                )}
              </div>
            </div>

            {/* Banner Hero */}
            <div className="space-y-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
              <div>
                <h3 className="text-sm font-bold text-slate-900">Banner Hero (Google Wallet)</h3>
                <p className="text-xs text-slate-500">Imagen panorámica 3:1 (se recorta y comprime a 1032 × 336 px JPEG). Aparece en la parte inferior de la tarjeta en Google Wallet.</p>
              </div>

              {isSafeAssetURL(bizHeroURL) ? (
                <img
                  src={bizHeroURL}
                  alt="Banner hero del negocio"
                  referrerPolicy="no-referrer"
                  className="aspect-[1032/336] w-full rounded-xl border border-slate-200 bg-white object-cover"
                />
              ) : (
                <div className="flex aspect-[1032/336] w-full items-center justify-center rounded-xl border border-dashed border-slate-300 bg-white text-xs text-slate-400">
                  Sin banner configurado (opcional)
                </div>
              )}

              <div className="flex flex-wrap gap-2">
                <label
                  className={`inline-flex min-h-[40px] items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                    !storageEnabled || assetBusy !== null
                      ? 'cursor-not-allowed bg-slate-200 text-slate-500'
                      : 'cursor-pointer bg-indigo-600 text-white hover:bg-indigo-700'
                  }`}
                >
                  <Upload className="h-4 w-4" />
                  <span>{assetBusy === 'hero' ? 'Optimizando y subiendo...' : bizHeroURL ? 'Cambiar banner' : 'Subir banner'}</span>
                  <input
                    type="file"
                    accept="image/png,image/jpeg"
                    disabled={!storageEnabled || assetBusy !== null}
                    onChange={(e) => void handleUploadAsset('hero', e)}
                    className="sr-only"
                  />
                </label>
                {bizHeroURL && (
                  <button
                    type="button"
                    disabled={!storageEnabled || assetBusy !== null}
                    onClick={() => void handleDeleteAsset('hero')}
                    className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs font-semibold text-red-700 hover:bg-red-100 disabled:opacity-50 cursor-pointer"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    Eliminar
                  </button>
                )}
              </div>
            </div>
          </section>
        </div>
      )}

      {/* TAB: EQUIPO DE RECEPCIÓN (RF03) */}
      {tab === 'staff' && (
        <div className="grid gap-6 lg:grid-cols-3">
          <form onSubmit={handleCreateStaff} className="h-fit space-y-4 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
            <h2 className="text-lg font-bold text-slate-900">Nueva cuenta de Recepción</h2>
            <div>
              <label htmlFor="adm-staff-name" className="mb-1 block text-sm font-medium text-slate-700">Nombre</label>
              <input id="adm-staff-name" required placeholder="Ej. Ana Caja" value={staffName} onChange={(e) => setStaffName(e.target.value)} className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
            </div>
            <div>
              <label htmlFor="adm-staff-email" className="mb-1 block text-sm font-medium text-slate-700">Correo electrónico</label>
              <input id="adm-staff-email" type="email" required placeholder="ana@tunegocio.mx" value={staffEmail} onChange={(e) => setStaffEmail(e.target.value)} className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm" />
            </div>
            <PasswordInput
              id="adm-staff-pw"
              label="Contraseña (mín. 8 caracteres)"
              value={staffPassword}
              onChange={setStaffPassword}
              placeholder="Mínimo 8 caracteres"
              autoComplete="new-password"
            />
            <button type="submit" className="w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 cursor-pointer">
              Crear cuenta
            </button>
          </form>

          <div className="lg:col-span-2 rounded-2xl border border-slate-200 bg-white p-6 shadow-xs">
            <h2 className="mb-4 text-lg font-bold text-slate-900">Personal del negocio</h2>
            <div className="divide-y divide-slate-100">
              {staffList.map((m) => (
                <div key={m.id} className="flex items-center justify-between py-3">
                  <div>
                    <p className="font-semibold text-slate-900">{m.name} <span className="ml-2 rounded-full bg-slate-100 px-2 py-0.5 text-xs">{m.role}</span></p>
                    <p className="text-xs text-slate-500">{m.email}</p>
                  </div>
                  {m.role === 'RECEPTION' && (
                    <button
                      type="button"
                      onClick={() => void handleToggleStaff(m)}
                      className={`rounded-lg px-3 py-1.5 text-xs font-semibold cursor-pointer ${
                        m.status === 'ACTIVE'
                          ? 'bg-red-50 text-red-700 hover:bg-red-100'
                          : 'bg-emerald-50 text-emerald-700 hover:bg-emerald-100'
                      }`}
                    >
                      {m.status === 'ACTIVE' ? 'Desactivar' : 'Reactivar'}
                    </button>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </main>
  );
}
