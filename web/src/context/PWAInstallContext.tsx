import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import {
  buildLoginShortcutURL,
  clearDeferredInstallPrompt,
  detectInstallPlatform,
  getDeferredInstallPrompt,
  initEarlyInstallPromptCapture,
  isStandaloneDisplayMode,
  subscribeDeferredInstallPrompt,
  type BeforeInstallPromptEvent,
  type InstallPlatform,
} from '../lib/pwa';

export type NativeInstallOutcome = 'accepted' | 'dismissed' | 'unavailable';

interface PWAInstallContextValue {
  isStandalone: boolean;
  canPromptNative: boolean;
  platform: InstallPlatform;
  installing: boolean;
  installedFeedback: boolean;
  loginShortcutURL: string;
  triggerNativeInstall: () => Promise<NativeInstallOutcome>;
}

const PWAInstallContext = createContext<PWAInstallContextValue | null>(null);

function readStandaloneNow(): boolean {
  if (typeof window === 'undefined') return false;
  const mq = typeof window.matchMedia === 'function' ? window.matchMedia('(display-mode: standalone)').matches : false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return isStandaloneDisplayMode({
    matchMediaStandalone: mq,
    navigatorStandalone: nav.standalone,
  });
}

function readPlatformNow(): InstallPlatform {
  if (typeof window === 'undefined') return 'desktop-other';
  return detectInstallPlatform({
    userAgent: window.navigator.userAgent,
    platform: window.navigator.platform,
    maxTouchPoints: window.navigator.maxTouchPoints,
  });
}

export function PWAInstallProvider({ children }: { children: ReactNode }) {
  const [deferredPrompt, setDeferredPrompt] = useState<BeforeInstallPromptEvent | null>(() => {
    initEarlyInstallPromptCapture();
    return getDeferredInstallPrompt();
  });
  const [isStandalone, setIsStandalone] = useState<boolean>(readStandaloneNow);
  const [installing, setInstalling] = useState(false);
  const [installedFeedback, setInstalledFeedback] = useState(false);

  const platform = useMemo<InstallPlatform>(readPlatformNow, []);
  const loginShortcutURL = useMemo(
    () => (typeof window !== 'undefined' ? buildLoginShortcutURL(window.location.origin) : '/login'),
    [],
  );

  useEffect(() => {
    initEarlyInstallPromptCapture();
    setDeferredPrompt(getDeferredInstallPrompt());

    const unsubscribe = subscribeDeferredInstallPrompt((evt) => {
      setDeferredPrompt(evt);
    });

    const handleInstalled = () => {
      setIsStandalone(true);
      setInstalledFeedback(true);
      setDeferredPrompt(null);
    };
    window.addEventListener('appinstalled', handleInstalled);

    const mediaQuery =
      typeof window.matchMedia === 'function' ? window.matchMedia('(display-mode: standalone)') : null;
    const handleMediaChange = () => {
      setIsStandalone(readStandaloneNow());
    };
    mediaQuery?.addEventListener?.('change', handleMediaChange);

    return () => {
      unsubscribe();
      window.removeEventListener('appinstalled', handleInstalled);
      mediaQuery?.removeEventListener?.('change', handleMediaChange);
    };
  }, []);

  useEffect(() => {
    if (!installedFeedback) return;
    const timer = window.setTimeout(() => setInstalledFeedback(false), 6000);
    return () => window.clearTimeout(timer);
  }, [installedFeedback]);

  const triggerNativeInstall = useCallback(async (): Promise<NativeInstallOutcome> => {
    const promptEvent = deferredPrompt ?? getDeferredInstallPrompt();
    if (!promptEvent) {
      return 'unavailable';
    }

    setInstalling(true);
    try {
      await promptEvent.prompt();
      const { outcome } = await promptEvent.userChoice;
      if (outcome === 'accepted') {
        setInstalledFeedback(true);
        setIsStandalone(true);
      }
      return outcome;
    } catch {
      return 'unavailable';
    } finally {
      // El evento beforeinstallprompt es de un solo uso por especificación.
      clearDeferredInstallPrompt();
      setDeferredPrompt(null);
      setInstalling(false);
    }
  }, [deferredPrompt]);

  return (
    <PWAInstallContext.Provider
      value={{
        isStandalone,
        canPromptNative: deferredPrompt !== null,
        platform,
        installing,
        installedFeedback,
        loginShortcutURL,
        triggerNativeInstall,
      }}
    >
      {children}
    </PWAInstallContext.Provider>
  );
}

export function usePWAInstall(): PWAInstallContextValue {
  const ctx = useContext(PWAInstallContext);
  if (!ctx) {
    throw new Error('usePWAInstall must be used inside PWAInstallProvider');
  }
  return ctx;
}
