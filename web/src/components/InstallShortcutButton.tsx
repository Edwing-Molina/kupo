import { useEffect, useId, useRef, useState } from 'react';
import { Check, CheckCircle2, Copy, Download, Share, Smartphone, X } from 'lucide-react';
import { usePWAInstall } from '../context/PWAInstallContext';
import type { InstallPlatform } from '../lib/pwa';

interface InstallShortcutButtonProps {
  /** 'card' para la vista mobile-first del cliente; 'compact' para cabeceras de Recepción y Admin. */
  variant?: 'card' | 'compact';
  className?: string;
}

interface PlatformGuide {
  badge: string;
  intro: string;
  steps: string[];
}

function guideForPlatform(platform: InstallPlatform): PlatformGuide {
  switch (platform) {
    case 'ios-safari':
      return {
        badge: 'iPhone / iPad (Safari)',
        intro: 'Agrega Kupo a tu pantalla de inicio en 3 pasos rápidos:',
        steps: [
          'Toca el botón Compartir (cuadro con flecha hacia arriba) en la barra de Safari.',
          'Desliza las opciones y elige "Agregar a pantalla de inicio".',
          'Toca "Agregar" para crear el ícono de Kupo.',
        ],
      };
    case 'ios-other':
      return {
        badge: 'iPhone / iPad',
        intro: 'En iOS, los accesos directos en pantalla de inicio se crean desde Safari:',
        steps: [
          'Copia el enlace directo de abajo y ábrelo en Safari.',
          'Toca Compartir (cuadro con flecha hacia arriba) → "Agregar a pantalla de inicio".',
          'Toca "Agregar" para abrir Kupo como una app.',
        ],
      };
    case 'in-app-webview':
      return {
        badge: 'Navegador integrado',
        intro: 'Estás abriendo Kupo desde una app externa. Para crear el acceso directo:',
        steps: [
          'Copia el enlace directo de abajo o toca el menú superior para "Abrir en Chrome / Safari".',
          'En tu navegador, elige "Instalar aplicación" o "Agregar a pantalla de inicio".',
        ],
      };
    case 'android-other':
      return {
        badge: 'Android',
        intro: 'Crea el ícono de Kupo en tu pantalla de inicio:',
        steps: [
          'Toca el menú del navegador (⋮) en la esquina superior derecha.',
          'Elige "Instalar aplicación" o "Agregar a la pantalla principal".',
          'Confirma tocando "Instalar" o "Agregar".',
        ],
      };
    case 'desktop-other':
      return {
        badge: 'Escritorio / Navegador',
        intro: 'Guarda Kupo como acceso directo para entrar sin recordar la dirección web:',
        steps: [
          'Abre el menú del navegador (⋮ / ⋯) o busca el ícono de instalar en la barra de direcciones.',
          'Selecciona "Instalar Kupo" o "Guardar y compartir → Crear acceso directo".',
          'También puedes copiar y fijar el enlace directo de abajo en tus favoritos.',
        ],
      };
  }
}

export function InstallShortcutButton({ variant = 'compact', className = '' }: InstallShortcutButtonProps) {
  const {
    isStandalone,
    canPromptNative,
    platform,
    installing,
    installedFeedback,
    loginShortcutURL,
    triggerNativeInstall,
  } = usePWAInstall();

  const [modalOpen, setModalOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState(false);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const titleId = useId();

  useEffect(() => {
    if (!modalOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setModalOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [modalOpen]);

  // Ocultar automáticamente si ya corre instalada en modo standalone (sin feedback recién completado).
  if (isStandalone && !installedFeedback) {
    return null;
  }

  if (installedFeedback) {
    if (variant === 'card') {
      return (
        <div
          role="status"
          className={`flex items-center gap-3 rounded-2xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900 ${className}`}
        >
          <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-600" />
          <p className="font-medium">¡Kupo instalado! Ya puedes abrir tu acceso directo desde la pantalla de inicio.</p>
        </div>
      );
    }

    return (
      <div
        role="status"
        className={`inline-flex min-h-[44px] items-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2 text-sm font-semibold text-emerald-800 ${className}`}
      >
        <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
        <span>Acceso directo instalado</span>
      </div>
    );
  }

  const handleAction = async () => {
    if (canPromptNative) {
      const outcome = await triggerNativeInstall();
      if (outcome === 'unavailable') {
        setModalOpen(true);
      }
      return;
    }
    setCopied(false);
    setCopyError(false);
    setModalOpen(true);
  };

  const handleCopyURL = async () => {
    setCopyError(false);
    try {
      if (!navigator.clipboard?.writeText) {
        throw new Error('clipboard unavailable');
      }
      await navigator.clipboard.writeText(loginShortcutURL);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 3000);
    } catch {
      setCopyError(true);
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  };

  const guide = guideForPlatform(platform);
  const actionLabel = installing
    ? 'Instalando...'
    : canPromptNative
      ? 'Instalar app Kupo'
      : 'Agregar acceso directo';

  return (
    <>
      {variant === 'card' ? (
        <section
          aria-label="Acceso directo a Kupo"
          className={`rounded-2xl border border-indigo-200/80 bg-white p-4 shadow-xs ${className}`}
        >
          <div className="flex items-start gap-3">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
              <Smartphone className="h-5 w-5" />
            </div>
            <div className="min-w-0 flex-1">
              <h2 className="text-sm font-bold text-slate-900">Acceso rápido en tu pantalla</h2>
              <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
                Crea un acceso directo a Kupo para entrar en un toque sin recordar la dirección web.
              </p>
            </div>
          </div>

          <button
            type="button"
            disabled={installing}
            onClick={() => void handleAction()}
            className="mt-3.5 inline-flex min-h-[48px] w-full items-center justify-center gap-2 rounded-xl bg-indigo-50 px-4 py-2.5 text-sm font-semibold text-indigo-700 transition-colors hover:bg-indigo-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:opacity-60 cursor-pointer"
          >
            <Download className="h-4 w-4 shrink-0" />
            <span>{actionLabel}</span>
          </button>
        </section>
      ) : (
        <button
          type="button"
          disabled={installing}
          onClick={() => void handleAction()}
          className={`inline-flex min-h-[48px] sm:min-h-[44px] items-center justify-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50/70 px-4 py-2 text-sm font-semibold text-indigo-700 transition-colors hover:bg-indigo-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:opacity-60 cursor-pointer ${className}`}
        >
          <Smartphone className="h-4 w-4 shrink-0" />
          <span>{installing ? 'Instalando...' : canPromptNative ? 'Instalar app' : 'Acceso directo'}</span>
        </button>
      )}

      {modalOpen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby={titleId}
          onClick={() => setModalOpen(false)}
          className="fixed inset-0 z-50 flex items-end justify-center bg-slate-900/60 p-4 backdrop-blur-xs sm:items-center"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-md rounded-3xl border border-slate-200 bg-white p-6 shadow-xl"
          >
            <div className="flex items-start justify-between gap-3">
              <div>
                <span className="inline-flex items-center gap-1.5 rounded-full bg-indigo-50 px-2.5 py-0.5 text-xs font-semibold text-indigo-700">
                  {platform === 'ios-safari' ? <Share className="h-3.5 w-3.5" /> : <Smartphone className="h-3.5 w-3.5" />}
                  {guide.badge}
                </span>
                <h2 id={titleId} className="mt-2 text-lg font-bold text-slate-900">
                  Agregar Kupo a tu pantalla de inicio
                </h2>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="Cerrar instrucciones"
                className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 cursor-pointer"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <p className="mt-2 text-sm text-slate-600">{guide.intro}</p>

            <ol className="mt-4 space-y-2.5">
              {guide.steps.map((step, idx) => (
                <li key={step} className="flex items-start gap-3 text-sm text-slate-800">
                  <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-indigo-600 text-xs font-bold text-white">
                    {idx + 1}
                  </span>
                  <span className="pt-0.5 leading-snug">{step}</span>
                </li>
              ))}
            </ol>

            <div className="mt-5 border-t border-slate-200 pt-4">
              <label htmlFor={`${titleId}-url`} className="block text-xs font-semibold uppercase tracking-wide text-slate-500">
                Enlace directo de acceso
              </label>
              <input
                ref={inputRef}
                id={`${titleId}-url`}
                type="text"
                readOnly
                value={loginShortcutURL}
                onFocus={(e) => e.currentTarget.select()}
                className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5 text-sm font-medium text-slate-800 focus:border-indigo-500 focus:outline-none"
              />

              <button
                type="button"
                onClick={() => void handleCopyURL()}
                className={`mt-3 inline-flex min-h-[48px] w-full items-center justify-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 cursor-pointer ${
                  copied
                    ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                    : 'bg-indigo-600 text-white hover:bg-indigo-700'
                }`}
              >
                {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                <span>{copied ? 'Enlace copiado al portapapeles' : 'Copiar enlace de acceso'}</span>
              </button>

              {copyError && (
                <p role="alert" className="mt-2 text-xs font-medium text-amber-700">
                  No se pudo copiar automáticamente. El enlace ya quedó seleccionado arriba para que lo copies manualmente.
                </p>
              )}
            </div>
          </div>
        </div>
      )}
    </>
  );
}
