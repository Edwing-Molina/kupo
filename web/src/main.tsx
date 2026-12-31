import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import { App } from './App';
import { initEarlyInstallPromptCapture } from './lib/pwa';

// Captura temprana de beforeinstallprompt antes de montar React (ADR 0010).
initEarlyInstallPromptCapture();

// Registro silencioso del Service Worker mínimo pass-through (RNF14).
if ('serviceWorker' in navigator && window.isSecureContext) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { updateViaCache: 'none' }).catch(() => {
      // Degradación limpia: la app funciona normalmente si el navegador bloquea Service Workers.
    });
  });
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
