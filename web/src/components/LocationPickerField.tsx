import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2,
  ExternalLink,
  Link2,
  Loader2,
  MapPin,
  Navigation,
  Search,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { resolveBusinessMapsURL } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { effectiveGoogleMapsURL, isSafeGoogleMapsURL, isValidCoordinates } from '../lib/location/mapsUrl';
import { getLocationSearchProvider } from '../lib/location/providerFactory';
import type { LocationCoordinates, LocationSuggestion } from '../lib/location/types';
import { LocationMapPicker } from './LocationMapPicker';

type CaptureMode = 'map' | 'link';

interface LocationPickerFieldProps {
  businessName: string;
  brandColor: string;
  logoURL: string | null;
  lat: string;
  lng: string;
  address: string;
  mapsURL: string;
  onChangeLat: (v: string) => void;
  onChangeLng: (v: string) => void;
  onChangeAddress: (v: string) => void;
  onChangeMapsURL: (v: string) => void;
  onUseMyLocation: () => void;
}

function safeColor(hex: string): string {
  return /^#[0-9A-Fa-f]{6}$/.test(hex) ? hex : '#0F766E';
}

function isSafeLogo(url: string | null): url is string {
  if (!url) return false;
  try {
    const p = new URL(url);
    return p.protocol === 'https:' || (p.protocol === 'http:' && (p.hostname === 'localhost' || p.hostname === '127.0.0.1'));
  } catch {
    return false;
  }
}

export function LocationPickerField({
  businessName,
  brandColor,
  logoURL,
  lat,
  lng,
  address,
  mapsURL,
  onChangeLat,
  onChangeLng,
  onChangeAddress,
  onChangeMapsURL,
  onUseMyLocation,
}: LocationPickerFieldProps) {
  const [mode, setMode] = useState<CaptureMode>('map');
  const [mapsInput, setMapsInput] = useState(mapsURL);
  const [resolving, setResolving] = useState(false);
  const [resolveFeedback, setResolveFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const [searchQuery, setSearchQuery] = useState('');
  const [suggestions, setSuggestions] = useState<LocationSuggestion[]>([]);
  const [searching, setSearching] = useState(false);
  const [searchEmpty, setSearchEmpty] = useState(false);
  const [reversing, setReversing] = useState(false);
  const [reverseNote, setReverseNote] = useState<{ kind: 'ok' | 'info'; text: string } | null>(null);
  const searchAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    setMapsInput(mapsURL);
  }, [mapsURL]);

  const parsedCoords = useMemo<LocationCoordinates | null>(() => {
    const la = Number.parseFloat(lat);
    const ln = Number.parseFloat(lng);
    return isValidCoordinates(la, ln) ? { lat: la, lng: ln } : null;
  }, [lat, lng]);

  const previewMapsURL = useMemo(
    () => effectiveGoogleMapsURL(mapsURL, parsedCoords),
    [mapsURL, parsedCoords],
  );

  const hasLocation = parsedCoords !== null || isSafeGoogleMapsURL(mapsURL);

  useEffect(() => {
    const trimmed = searchQuery.trim();
    if (trimmed.length < 3) {
      setSuggestions([]);
      setSearching(false);
      setSearchEmpty(false);
      return;
    }

    const timer = window.setTimeout(() => {
      searchAbortRef.current?.abort();
      const ctrl = new AbortController();
      searchAbortRef.current = ctrl;
      setSearching(true);
      setSearchEmpty(false);

      const provider = getLocationSearchProvider();
      void provider
        .search(trimmed, ctrl.signal)
        .then((items) => {
          if (ctrl.signal.aborted) return;
          setSuggestions(items);
          setSearchEmpty(items.length === 0);
        })
        .catch(() => {
          if (!ctrl.signal.aborted) {
            setSuggestions([]);
            setSearchEmpty(true);
          }
        })
        .finally(() => {
          if (!ctrl.signal.aborted) {
            setSearching(false);
          }
        });
    }, 600);

    return () => {
      window.clearTimeout(timer);
      searchAbortRef.current?.abort();
    };
  }, [searchQuery]);

  const handleResolveMapsLink = async () => {
    const raw = mapsInput.trim();
    if (!raw) {
      onChangeMapsURL('');
      setResolveFeedback(null);
      return;
    }
    setResolving(true);
    setResolveFeedback(null);
    setReverseNote(null);
    try {
      const res = await resolveBusinessMapsURL(raw);
      onChangeLat(res.latitude.toFixed(6));
      onChangeLng(res.longitude.toFixed(6));
      onChangeMapsURL(res.maps_url);
      setMapsInput(res.maps_url);
      if (!address.trim() && res.suggested_address) {
        onChangeAddress(res.suggested_address);
      }
      setResolveFeedback({
        kind: 'ok',
        text: 'Ubicación extraída de Google Maps. Revisa la vista previa abajo y guarda tus cambios.',
      });
      setMode('map');
    } catch (err) {
      setResolveFeedback({
        kind: 'err',
        text: friendlyErrorMessage(
          err,
          'No pudimos leer ese enlace de Google Maps. Verifica que sea un link oficial o señala el punto en el mapa.',
        ),
      });
    } finally {
      setResolving(false);
    }
  };

  const handleSelectSuggestion = (s: LocationSuggestion) => {
    onChangeLat(s.lat.toFixed(6));
    onChangeLng(s.lng.toFixed(6));
    if (!address.trim()) {
      onChangeAddress(s.shortAddress);
    }
    setSearchQuery('');
    setSuggestions([]);
    setSearchEmpty(false);
    setResolveFeedback(null);
    setReverseNote(null);
  };

  const handlePinChange = (coords: LocationCoordinates) => {
    onChangeLat(coords.lat.toFixed(6));
    onChangeLng(coords.lng.toFixed(6));
    setResolveFeedback(null);
    setReverseNote(null);
  };

  const handleReverseGeocode = async () => {
    if (!parsedCoords) return;
    setReversing(true);
    setReverseNote(null);
    try {
      const provider = getLocationSearchProvider();
      const suggested = await provider.reverseGeocode(parsedCoords.lat, parsedCoords.lng);
      if (suggested) {
        onChangeAddress(suggested);
        setReverseNote({ kind: 'ok', text: 'Dirección autocompletada desde el pin. Puedes editarla si falta número o referencia.' });
      } else {
        setReverseNote({ kind: 'info', text: 'No encontramos una calle exacta para ese punto; escríbela manualmente abajo.' });
      }
    } finally {
      setReversing(false);
    }
  };

  const handleClearLocation = () => {
    onChangeLat('');
    onChangeLng('');
    onChangeMapsURL('');
    setMapsInput('');
    setResolveFeedback(null);
    setReverseNote(null);
  };

  const accentHex = safeColor(brandColor);

  return (
    <div className="space-y-5">
      {/* Encabezado semántico de estado (color + ícono + texto, WCAG AA) */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5">
        <div className="flex items-center gap-2 text-xs font-semibold">
          {hasLocation ? (
            <>
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
              <span className="text-emerald-800">
                {isSafeGoogleMapsURL(mapsURL) ? 'Ficha de Google Maps vinculada' : 'Ubicación fijada en el mapa'}
              </span>
            </>
          ) : (
            <>
              <MapPin className="h-4 w-4 shrink-0 text-slate-400" />
              <span className="text-slate-600">Sin ubicación configurada</span>
            </>
          )}
        </div>

        {hasLocation && (
          <button
            type="button"
            onClick={handleClearLocation}
            className="inline-flex min-h-[36px] items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-semibold text-red-700 transition-colors hover:bg-red-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-red-600 cursor-pointer"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>Quitar ubicación</span>
          </button>
        )}
      </div>

      {/* Selector de método en 2 pestañas claras */}
      <div className="space-y-3">
        <div role="tablist" aria-label="Método para ubicar tu negocio" className="grid grid-cols-2 gap-1.5 rounded-xl bg-slate-100 p-1">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'map'}
            onClick={() => setMode('map')}
            className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 cursor-pointer sm:text-sm ${
              mode === 'map'
                ? 'bg-white text-indigo-700 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <MapPin className="h-4 w-4 shrink-0" />
            <span>Buscar en el mapa</span>
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'link'}
            onClick={() => setMode('link')}
            className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 cursor-pointer sm:text-sm ${
              mode === 'link'
                ? 'bg-white text-indigo-700 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <Link2 className="h-4 w-4 shrink-0" />
            <span>Enlace Google Maps</span>
          </button>
        </div>

        {/* MODO 1: Buscador + GPS + Mapa interactivo */}
        {mode === 'map' && (
          <div role="tabpanel" className="space-y-3">
            <div className="flex flex-col gap-2 sm:flex-row">
              <div className="relative flex-1">
                <label htmlFor="adm-loc-search" className="sr-only">
                  Buscar dirección o calle en el mapa
                </label>
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                <input
                  id="adm-loc-search"
                  type="search"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="Busca tu calle, colonia o ciudad..."
                  className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white pl-10 pr-10 text-sm text-slate-900 placeholder:text-slate-400 focus:border-indigo-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500/20"
                />
                {searching && (
                  <Loader2 className="absolute right-3.5 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-indigo-600" />
                )}
              </div>

              <button
                type="button"
                onClick={onUseMyLocation}
                className="inline-flex min-h-[44px] shrink-0 items-center justify-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 transition-colors hover:bg-slate-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 cursor-pointer"
              >
                <Navigation className="h-4 w-4 text-indigo-600" />
                <span>Mi ubicación</span>
              </button>
            </div>

            {suggestions.length > 0 && (
              <ul
                aria-label="Sugerencias de dirección"
                className="divide-y divide-slate-100 overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm"
              >
                {suggestions.map((item) => (
                  <li key={item.id}>
                    <button
                      type="button"
                      onClick={() => handleSelectSuggestion(item)}
                      className="flex min-h-[44px] w-full items-start gap-2.5 px-3.5 py-2.5 text-left text-xs text-slate-700 transition-colors hover:bg-indigo-50/70 focus-visible:bg-indigo-50 focus-visible:outline-none cursor-pointer"
                    >
                      <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-indigo-600" />
                      <span className="leading-snug">{item.label}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}

            {searchEmpty && !searching && (
              <p role="status" className="rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs text-slate-600">
                Sin coincidencias exactas. Toca directamente en el mapa o pega tu enlace en la pestaña <strong>Enlace Google Maps</strong>.
              </p>
            )}

            <LocationMapPicker value={parsedCoords} onChange={handlePinChange} />

            <p className="text-xs text-slate-500">
              {parsedCoords
                ? 'Arrastra el pin o haz clic en otro punto para ajustar la entrada exacta de tu negocio.'
                : 'Haz clic sobre el mapa para colocar el pin de tu local (también puedes pegar tu enlace de Google Maps).'}
            </p>
          </div>
        )}

        {/* MODO 2: Pegar enlace de Google Maps */}
        {mode === 'link' && (
          <div role="tabpanel" className="space-y-3 rounded-2xl border border-slate-200 bg-slate-50/70 p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0 flex-1">
                <label htmlFor="adm-biz-maps-url" className="block text-sm font-semibold text-slate-800">
                  Pega el enlace de Google Maps de tu negocio
                </label>
                <p className="mt-0.5 text-xs text-slate-600">
                  Abre Google Maps, busca tu local, toca <strong>Compartir → Copiar vínculo</strong> y pégalo aquí.
                </p>
              </div>
              <a
                href={previewMapsURL && isSafeGoogleMapsURL(previewMapsURL) ? previewMapsURL : 'https://www.google.com/maps'}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-[38px] shrink-0 items-center gap-1.5 rounded-xl border border-indigo-200 bg-white px-3 py-1.5 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
              >
                <MapPin className="h-3.5 w-3.5" />
                <span>Abrir Google Maps</span>
                <ExternalLink className="h-3.5 w-3.5" />
              </a>
            </div>

            <div className="flex flex-col gap-2 sm:flex-row">
              <input
                id="adm-biz-maps-url"
                type="url"
                value={mapsInput}
                onChange={(e) => {
                  const v = e.target.value;
                  setMapsInput(v);
                  const trimmed = v.trim();
                  if (trimmed === '') {
                    onChangeMapsURL('');
                    setResolveFeedback(null);
                  } else if (isSafeGoogleMapsURL(trimmed)) {
                    onChangeMapsURL(trimmed);
                  }
                }}
                placeholder="https://maps.app.goo.gl/..."
                className="min-h-[44px] flex-1 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-indigo-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500/20"
              />
              <button
                type="button"
                disabled={resolving || !mapsInput.trim()}
                onClick={() => void handleResolveMapsLink()}
                className="inline-flex min-h-[44px] shrink-0 items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-indigo-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:opacity-50 cursor-pointer"
              >
                {resolving && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>{resolving ? 'Extrayendo...' : 'Extraer ubicación'}</span>
              </button>
            </div>

            {mapsInput.trim() !== '' && mapsInput.trim() !== mapsURL.trim() && !resolving && (
              <p className="text-xs font-medium text-amber-800">
                Pulsa <strong>Extraer ubicación</strong> para fijar automáticamente el pin en el mapa.
              </p>
            )}
          </div>
        )}

        {resolveFeedback && (
          <div
            role={resolveFeedback.kind === 'err' ? 'alert' : 'status'}
            className={`rounded-xl border px-3.5 py-2.5 text-xs font-medium ${
              resolveFeedback.kind === 'ok'
                ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
                : 'border-red-200 bg-red-50 text-red-800'
            }`}
          >
            {resolveFeedback.text}
          </div>
        )}
      </div>

      {/* Dirección legible para clientes (integrada con autocompletado desde el pin) */}
      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <label htmlFor="adm-biz-addr" className="text-sm font-medium text-slate-700">
            Dirección visible del local
          </label>
          {parsedCoords && (
            <button
              type="button"
              disabled={reversing}
              onClick={() => void handleReverseGeocode()}
              className="inline-flex min-h-[36px] items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:opacity-50 cursor-pointer"
            >
              {reversing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
              <span>{reversing ? 'Consultando...' : 'Autocompletar desde el pin'}</span>
            </button>
          )}
        </div>

        <input
          id="adm-biz-addr"
          type="text"
          maxLength={200}
          placeholder="Ej. Calle 60 #123, Centro, Mérida"
          value={address}
          onChange={(e) => onChangeAddress(e.target.value)}
          className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-indigo-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500/20"
        />

        <div className="flex items-center justify-between gap-2 text-xs">
          <span className={reverseNote?.kind === 'ok' ? 'text-emerald-700' : 'text-slate-500'}>
            {reverseNote ? reverseNote.text : 'Se mostrará en Mis Sellos y en el reverso del pase Wallet.'}
          </span>
          <span className="shrink-0 tabular-nums text-slate-400">{address.length}/200</span>
        </div>
      </div>

      {/* Vista previa en vivo (06-ux-ui: cómo lo verán los clientes en Mis Sellos) */}
      <div className="space-y-2 rounded-2xl border border-slate-200 bg-slate-50/70 p-4">
        <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">
          Vista previa en Mis Sellos del cliente
        </p>

        <div
          style={{ borderTopColor: accentHex, borderTopWidth: '4px' }}
          className="rounded-xl border border-slate-200 bg-white p-3.5 shadow-xs"
        >
          <div className="flex items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-2.5">
              {isSafeLogo(logoURL) && (
                <img
                  src={logoURL}
                  alt=""
                  referrerPolicy="no-referrer"
                  className="h-9 w-9 shrink-0 rounded-lg border border-slate-200 bg-white object-contain p-0.5"
                />
              )}
              <p className="truncate text-sm font-bold text-slate-900">{businessName || 'Tu negocio'}</p>
            </div>
            <span className="shrink-0 rounded-full bg-indigo-50 px-2.5 py-0.5 text-xs font-bold text-indigo-700">
              3 / 8
            </span>
          </div>

          <p className="mt-2 flex items-start gap-1.5 text-xs text-slate-600">
            <MapPin className="mt-0.5 h-3.5 w-3.5 shrink-0 text-slate-400" />
            <span className={address.trim() ? 'leading-snug' : 'italic text-slate-400'}>
              {address.trim() || 'Escribe la dirección visible arriba para mostrarla aquí'}
            </span>
          </p>

          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2.5">
            {previewMapsURL && isSafeGoogleMapsURL(previewMapsURL) ? (
              <a
                href={previewMapsURL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-[38px] items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50/70 px-3 py-1.5 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-100"
              >
                <MapPin className="h-3.5 w-3.5" />
                <span>Cómo llegar</span>
                <ExternalLink className="h-3 w-3" />
              </a>
            ) : (
              <span className="text-xs text-slate-400">
                Fija un punto en el mapa o pega un enlace para activar el botón &ldquo;Cómo llegar&rdquo;.
              </span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
