/*
 * Kupo PWA Service Worker (ERS v2.2 — RF22, RNF14; ADR 0010).
 *
 * Política estricta de seguridad en dispositivos compartidos:
 * - CERO Cache Storage: jamás almacena respuestas de /api/*, cookies, tokens ni HTML autenticado.
 * - No intercepta (return inmediato sin event.respondWith) solicitudes /api/*, métodos no-GET ni orígenes externos.
 */

self.addEventListener('install', () => {
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const keys = await caches.keys();
      await Promise.all(keys.map((key) => caches.delete(key)));
      await self.clients.claim();
    })(),
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') {
    return;
  }

  let url;
  try {
    url = new URL(request.url);
  } catch {
    return;
  }

  if (url.origin !== self.location.origin) {
    return;
  }

  if (url.pathname.startsWith('/api/')) {
    return;
  }

  // Pass-through directo sin caché (RNF14): garantiza datos siempre frescos sin fugas entre sesiones.
});
