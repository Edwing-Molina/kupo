# 0010. Redirección Automática de Sesión Activa y Acceso Directo PWA (`v2.2`)

- **Estado:** Aceptado
- **Fecha:** 2026-12-30

## Contexto

En operación real (ERS v2.2 — `RF21`, `RF22`, `RNF14`), los usuarios de **Kupo** (`Cliente`, `Recepción` y `Administrador`) presentan dos puntos de fricción frecuentes:

1. **Confusión al volver a rutas públicas con sesión activa:** cuando un usuario ya autenticado abre `/` (landing promocional), `/login`, `/register/*`, `/forgot-password` o una ruta inválida (`*`), la SPA actualmente renderiza la landing o el formulario de login como si estuviera desconectado. Adicionalmente, en `web/src/lib/api.ts`, la condición `!path.startsWith('/api/v1/auth/')` impedía que `GET /api/v1/auth/me` ejecutara `tryRefreshSession()` al expirar el `access_token` (15 min), cerrando la sesión en el frontend aunque existiera una cookie `refresh_token` vigente (7 días).
2. **Dificultad para recordar la URL y sensación de app instalada:** los usuarios requieren un botón claro en el home de cada rol para crear un acceso directo en su pantalla de inicio o escritorio, comportándose como una app instalada (`standalone`) que abre directo en `/login` (y redirige a su panel si la sesión sigue vigente).

A su vez, Kupo opera en **dispositivos compartidos** en negocios físicos (tablets o PCs de mostrador compartidos por turnos de Recepción), por lo que la capa PWA debe garantizar aislamiento estricto de caché (`RNF14`).

## Decisión

### 1. Continuidad de Sesión en `apiRequest` (`web/src/lib/api.ts`) y Cierre Determinista (`Navbar` / `AuthContext`)
- Reemplazar la exclusión genérica `!path.startsWith('/api/v1/auth/')` por una **allowlist fail-closed** `shouldAutoRefreshPath(path)`:
  - Retorna `true` únicamente para `cleanPath === '/api/v1/auth/me'` o rutas fuera de `/api/v1/auth/` (protegiendo automáticamente `/api/v1/auth/login/*`, `/api/v1/auth/register/*`, `/api/v1/auth/refresh`, `/api/v1/auth/logout`, `/api/v1/auth/forgot-password`, `/api/v1/auth/reset-password` y cualquier futuro endpoint bajo `/api/v1/auth/*`).
- Así, `GET /api/v1/auth/me` (usado por `AuthContext` en el arranque) intenta **una única vez** `POST /api/v1/auth/refresh` (con singleflight `refreshPromise` anti-doble-rotación incluso bajo React 19 `<StrictMode>`) si recibe `401` y reintenta `GET /api/v1/auth/me` antes de resolver `session = null`.
- **Cierre de sesión sin condición de carrera (`Salir` → `/`):** `AuthContext` expone estado `loggingOut` durante `logout()` (para que `RequireRole` muestre un loader neutro en lugar de competir con `<Navigate to="/login" replace />`), y `Navbar.handleLogout` navega a `'/'` con `{ replace: true }` antes de liberar `loggingOut` (o mediante `onAfterLogout`), garantizando aterrizaje determinista en `/` (landing pública) sin rebotes a `/login`.

### 2. Guardias de Rutas en React Router (`web/src/App.tsx` y `ResetPasswordPage.tsx`)
Se introducen dos guardias declarativos complementarios a `RequireRole`:
- **`GuestOnly`:** envuelve `/`, `/login`, `/register/business`, `/register/customer` y `/forgot-password`.
  - Si `loading === true`: muestra pantalla de carga neutra (`Cargando Kupo...`) evitando parpadeos (*no flash*) de formularios o redirecciones tardías.
  - Si `session !== null`: redirige inmediatamente con `<Navigate to={homePathForRole(session.role)} replace />`.
  - Si `session === null`: renderiza la ruta de invitado normalmente.
- **`ResetPasswordGate` + `ResetPasswordPage`:** envuelve `/reset-password`.
  - **Latcheo inicial del token (`useState`):** al montar, evalúa una única vez `Boolean(searchParams.get('token')?.trim())` y lo fija en estado local. De este modo, cuando `ResetPasswordPage` limpia `?token=` de la barra de direcciones vía `window.history.replaceState` (`ADR 0006`), ningún re-render posterior expulsa al usuario a mitad del formulario.
  - Si llegó con token no vacío, permite renderizar `ResetPasswordPage` incluso con una sesión activa previa en el navegador (soporta recuperación en equipos compartidos). Si llegó sin token y existe `session !== null`, redirige con `replace` a `homePathForRole(session.role)`.
  - Al completar el cambio (`done === true`), si existía `session !== null` en el navegador, el CTA **"Ir a iniciar sesión"** ejecuta `await logout()` antes de navegar a `/login` (`replace: true`), evitando que `GuestOnly` rebote a la sesión anterior.
- **`WildcardRedirect` (`path="*"`):**
  - Mientras `loading`, muestra el indicador neutro; si `session !== null`, redirige a `homePathForRole(session.role)`; si no, redirige a `/`.

### 3. Arquitectura PWA Instalable y Captura Temprana de `beforeinstallprompt`
- **Manifiesto Web (`web/public/site.webmanifest`):**
  - `id: "/login"`, `start_url: "/login"`, `scope: "/"`, `display: "standalone"`.
  - Íconos PNG raster generados a partir de la marca institucional Kupo (`favicon.svg`): `icon-192.png` (`192×192`, `any`), `icon-512.png` (`512×512`, `any`) e `icon-512-maskable.png` (`512×512`, `maskable` con zona segura ≥ 80%), además de `apple-touch-icon.png` (`180×180`) referenciado en `web/index.html` junto con `<meta name="mobile-web-app-capable" content="yes" />`, `<meta name="apple-mobile-web-app-capable" content="yes" />` y `<meta name="apple-mobile-web-app-title" content="Kupo" />`.
- **Captura a nivel de módulo + `PWAInstallProvider` (`web/src/lib/pwa.ts` & `web/src/context/PWAInstallContext.tsx`):**
  - El listener global de `beforeinstallprompt` se registra a nivel de módulo **antes de `createRoot`** en `main.tsx` para no perder el evento en cargas rápidas; `PWAInstallProvider` recoge el evento retenido al montar y continúa escuchando eventos subsecuentes y `appinstalled`.
  - Al invocar `deferredPrompt.prompt()`, tras resolver `await deferredPrompt.userChoice` (sea `accepted` o `dismissed`), limpia siempre `deferredPrompt = null` (el evento es de uso único según la especificación).
  - Detecta estado instalado (`window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true`) y cambios en `display-mode`.
  - Detecta plataforma mediante función pura testeable `detectInstallPlatform(ua, platform, maxTouchPoints)` cubriendo `ios-safari` (incluyendo iPadOS 13+ donde `platform === 'MacIntel' && maxTouchPoints > 1`), `ios-other`, `in-app-webview` (WhatsApp, Instagram, Facebook, Line), `android-other` y `desktop-other`.
- **UI Reutilizable (`InstallShortcutButton` + `InstallShortcutModal`):**
  - Renderizado en el home de los 3 roles: `CustomerPortalPage` (`section === 'home'`), `ReceptionPage` (cabecera principal) y `AdminPage` (cabecera principal).
  - Oculto automáticamente cuando `isStandalone === true` o tras completarse la instalación.
  - Si `canPromptNative` (`deferredPrompt !== null`): ejecuta `prompt()` nativo en 1 toque con feedback visual.
  - Si no hay prompt nativo (iOS Safari, Firefox, WebViews o tras cancelar un prompt previo): abre modal accesible (`role="dialog"`, `aria-modal="true"`, cierre por `Escape`, botón cerrar y backdrop) con pasos visuales breves adaptados a la plataforma + botón **"Copiar enlace de acceso"** (`${window.location.origin}/login`) con fallback manual si `navigator.clipboard` no está disponible.

### 4. Service Worker Mínimo y Seguro (`web/public/sw.js` — `RNF14`)
- Registro silencioso y no bloqueante en `web/src/main.tsx` con `navigator.serviceWorker.register('/sw.js', { updateViaCache: 'none' })` solo si `'serviceWorker' in navigator` y el contexto es seguro (HTTPS o `localhost`).
- **Política estricta de cero caché y cero intercepción de `/api/*`:**
  - `sw.js` **no crea ni escribe ningún Cache Storage** para respuestas de `/api/*`, HTML autenticado ni recursos dinámicos.
  - En `install`: `self.skipWaiting()`; en `activate`: purga defensivamente cualquier caché antiguo (`caches.keys()`) y ejecuta `self.clients.claim()`.
  - **Sin `event.respondWith` sobre `/api/*`, métodos mutables ni orígenes externos:** para `method !== 'GET'`, `origin !== self.location.origin` o `pathname.startsWith('/api/')` hace `return;` inmediato (deja pasar directo a red del navegador, preservando intactas cookies, descargas binarias `.pkpass` y errores HTTP).
- En `web/public/_headers` (Cloudflare Pages):
  - **Preservar intacta** la regla existente de `ADR 0006`: `/reset-password` → `Referrer-Policy: no-referrer`.
  - `/sw.js` servido con `Cache-Control: no-cache, no-store, must-revalidate` y `X-Content-Type-Options: nosniff` (sin `Service-Worker-Allowed`, redundante al estar en `/`).
  - `/site.webmanifest` servido con `Content-Type: application/manifest+json; charset=utf-8` y `Cache-Control: public, max-age=3600`.

### 5. Fronteras de Arquitectura
- Alcance **100% Frontend (`web/`) y documentación (`docs/`)**.
- Cero cambios en `internal/domain/**`, `internal/application/**`, `internal/infrastructure/**`, `cmd/**` ni `migrations/**`.
- Cero nuevas dependencias de producción en `web/package.json` ni en `go.mod`.

## Alternativas Consideradas

1. **Usar `vite-plugin-pwa` / Workbox con precaching completo:**
   - *Pros:* soporte offline automático para assets.
   - *Contras:* añade dependencia de build, riesgo de servir bundles desincronizados tras despliegues en Cloudflare Pages y superficie extra de caché en dispositivos compartidos cuando el modo offline está explícitamente fuera de alcance (`v2.2`).
2. **Apuntar `start_url` a `/` en lugar de `/login`:**
   - *Pros:* conserva la configuración previa del manifest.
   - *Contras:* cuando la sesión de 7 días expira, abrir la app instalada mostraría la landing promocional en lugar del login directo que pidió el usuario. Con `start_url: "/login"` + `RF21`, con sesión activa entra directo al panel y sin sesión entra directo al login.
3. **Capturar `beforeinstallprompt` dentro del botón en lugar de un Context global:**
   - *Pros:* un archivo menos.
   - *Contras:* el navegador suele disparar `beforeinstallprompt` al cargar `/login`; si el listener solo se montara en `/app`, el evento se perdería y el usuario siempre vería el modal manual en lugar del prompt nativo.

## Consecuencias

- **Positivas:**
  - Experiencia fluida tipo app nativa: un toque desde pantalla de inicio entra directo al panel del rol mientras dure el `refresh_token` (7 días), o directo al login si expiró.
  - Cero fugas de datos entre sesiones en equipos compartidos de recepción (`RNF14`).
  - Sin nuevas dependencias externas ni complejidad operativa en Cloud Run o Neon.
- **Trade-offs aceptados:**
  - En navegadores que no implementan `beforeinstallprompt` (iOS Safari, Firefox, WebViews embebidos), la creación del acceso directo requiere 2 toques guiados por el usuario en el menú del navegador; se mitiga con instrucciones específicas por plataforma (incluyendo detección de iPadOS 13+ y WebViews embebidos) y copiado en 1 toque de `<origin>/login`.
  - En la carga inicial de la SPA por un visitante anónimo en `/`, `AuthProvider` ejecuta `GET /api/v1/auth/me` (`401`) seguido de un único intento `POST /api/v1/auth/refresh` (`400`) antes de renderizar la landing. Como `AuthProvider` se monta una sola vez por encima de `BrowserRouter`, no se repite en navegaciones internas y su consumo sobre `authRL` (30 req/min/IP) es acotado (1 intento por carga de pestaña).
