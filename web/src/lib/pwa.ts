export type InstallPlatform =
  | 'ios-safari'
  | 'ios-other'
  | 'in-app-webview'
  | 'android-other'
  | 'desktop-other';

export interface BeforeInstallPromptEvent extends Event {
  readonly platforms: string[];
  readonly userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
  prompt(): Promise<void>;
}

/**
 * RF21 (ADR 0010 — allowlist estricta normalizada, fail-closed):
 * Permite auto-refresh ante 401 únicamente para /api/v1/auth/me y rutas de recursos
 * protegidos (/api/v1/admin/*, /api/v1/reception/*, /api/v1/customer/*).
 */
export function shouldAutoRefreshPath(path: string): boolean {
  if (!path.startsWith('/') || path.startsWith('//')) {
    return false;
  }
  try {
    const parsed = new URL(path, 'https://kupo.invalid');
    if (parsed.origin !== 'https://kupo.invalid') {
      return false;
    }
    const p = parsed.pathname;
    return (
      p === '/api/v1/auth/me' ||
      p.startsWith('/api/v1/admin/') ||
      p.startsWith('/api/v1/reception/') ||
      p.startsWith('/api/v1/customer/')
    );
  } catch {
    return false;
  }
}

export interface PlatformProbe {
  userAgent: string;
  platform?: string;
  maxTouchPoints?: number;
}

/**
 * RF22: Detecta plataforma para mostrar instrucciones precisas de instalación
 * cuando el navegador no ofrece `beforeinstallprompt`.
 */
export function detectInstallPlatform({ userAgent, platform = '', maxTouchPoints = 0 }: PlatformProbe): InstallPlatform {
  const ua = userAgent || '';

  // WebViews embebidos (WhatsApp, Instagram, Facebook, Line, Android WebView)
  if (/FBAN|FBAV|Instagram|WhatsApp|Line\/|Snapchat|; wv\)/i.test(ua)) {
    return 'in-app-webview';
  }

  // iOS (iPhone/iPad/iPod) e iPadOS 13+ (reporta MacIntel con touch points > 1)
  const isIOS = /iPhone|iPad|iPod/i.test(ua) || (platform === 'MacIntel' && maxTouchPoints > 1);
  if (isIOS) {
    const isAlternativeIOSBrowser = /CriOS|FxiOS|EdgiOS|OPiOS|DuckDuckGo/i.test(ua);
    const isSafari = /Safari/i.test(ua) && !isAlternativeIOSBrowser;
    return isSafari ? 'ios-safari' : 'ios-other';
  }

  if (/Android/i.test(ua)) {
    return 'android-other';
  }

  return 'desktop-other';
}

export interface StandaloneProbe {
  matchMediaStandalone: boolean;
  navigatorStandalone?: boolean;
}

/** Detecta si la app corre ya instalada en modo standalone (Chromium o iOS Safari). */
export function isStandaloneDisplayMode({ matchMediaStandalone, navigatorStandalone }: StandaloneProbe): boolean {
  return Boolean(matchMediaStandalone || navigatorStandalone);
}

/** Construye la URL canónica de acceso directo hacia /login validando esquema http(s). */
export function buildLoginShortcutURL(origin: string): string {
  try {
    const parsed = new URL(origin);
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
      return '/login';
    }
    return `${parsed.origin}/login`;
  } catch {
    return '/login';
  }
}

// --- Captura temprana a nivel de módulo para no perder beforeinstallprompt ---

type PromptListener = (event: BeforeInstallPromptEvent | null) => void;

let earlyDeferredPrompt: BeforeInstallPromptEvent | null = null;
let earlyCaptureInitialized = false;
const promptListeners = new Set<PromptListener>();

function notifyPromptListeners(event: BeforeInstallPromptEvent | null): void {
  for (const listener of promptListeners) {
    listener(event);
  }
}

/**
 * Registra el listener global `beforeinstallprompt` antes de montar React
 * para garantizar que el evento nunca se pierda en cargas rápidas.
 */
export function initEarlyInstallPromptCapture(): void {
  if (earlyCaptureInitialized || typeof window === 'undefined') {
    return;
  }
  earlyCaptureInitialized = true;

  window.addEventListener('beforeinstallprompt', (e: Event) => {
    e.preventDefault();
    earlyDeferredPrompt = e as BeforeInstallPromptEvent;
    notifyPromptListeners(earlyDeferredPrompt);
  });

  window.addEventListener('appinstalled', () => {
    earlyDeferredPrompt = null;
    notifyPromptListeners(null);
  });
}

export function getDeferredInstallPrompt(): BeforeInstallPromptEvent | null {
  return earlyDeferredPrompt;
}

export function clearDeferredInstallPrompt(): void {
  earlyDeferredPrompt = null;
  notifyPromptListeners(null);
}

export function subscribeDeferredInstallPrompt(listener: PromptListener): () => void {
  promptListeners.add(listener);
  return () => {
    promptListeners.delete(listener);
  };
}
