# 0011. Selector Interactivo de Ubicación Desacoplado (Leaflet/OSM), Resolución Anti-SSRF de Enlaces Google Maps y Dirección en Mis Sellos (`v2.3`)

- **Estado:** Aceptado
- **Fecha:** 2026-12-30

## Contexto

En `v2.0` (`RF14`), la ubicación principal del negocio se capturaba escribiendo manualmente `latitude` y `longitude` WGS 84 (o usando el GPS del navegador, que solo sirve si el administrador está físicamente dentro del local). Además, en `v2.1`, la dirección del local y su enlace a Google Maps únicamente se incluían en el pase de Google Wallet (`RF16`), sin mostrarse en la vista web **Mis Sellos** (`RF11`).

Para `v2.3` (`RF23`, ampliaciones `RF11`/`RF14`/`RF16`, `RNF15`), se requiere:
1. Permitir al `Administrador` configurar la ubicación sin fricción (pegando un enlace de Google Maps largo o corto `maps.app.goo.gl`, buscando una dirección o arrastrando un pin en un mapa interactivo) operando a **$0 (sin tarjeta ni billing obligatorio en GCP)**.
2. Dejar el frontend **arquitectónicamente desacoplado** para poder enchufar **Google Maps Platform (Places Autocomplete + Maps JS API)** en el futuro mediante configuración sin reescribir `AdminPage` ni el backend.
3. Persistir el enlace oficial `maps_url` del negocio (cuando exista) y mostrar la **dirección + botón "Cómo llegar"** en **Mis Sellos** (`/app/stamps`) y en **Google Wallet** (`linksModuleData`).

## Decisión

### 1. Value Objects `vo.MapsURL` / `vo.ResolvableMapsURL` y `Location.EffectiveMapsURL()`
- Se añade `internal/domain/vo/maps_url.go` (librería estándar pura) con dos Value Objects que comparten la misma validación estricta de esquema/host/path/BiDi/control:
  - **`vo.MapsURL`** (≤ **500 runes** tras `TrimSpace`, opcional): invariante del enlace **canónico persistido** en `businesses.maps_url`.
  - **`vo.ResolvableMapsURL`** (≤ **2048 runes** tras `TrimSpace`, obligatorio): invariante de entrada para resolución y saltos de redirección (soporta URLs largas reales de Google Maps escritorio de 600–1200 caracteres).
- Validación estricta de allowlist oficial de Google Maps (esquema `https` normalizado a minúsculas para coincidir con el `CHECK` de PostgreSQL, `u.User == nil`, `u.Port() == ""`, `u.Opaque == ""`, sin `\` backslash ni punto final en host):
  - `maps.app.goo.gl` con path no vacío (`len(path) > 1`)
  - `goo.gl` con prefijo exacto `/maps/`
  - `maps.google.<tld>` (p. ej. `maps.google.com`, `maps.google.com.mx`, `maps.google.es`; máx. 2 segmentos TLD ASCII `[a-z]{2,3}`) con `path == "" || path == "/" || path == "/maps" || strings.HasPrefix(path, "/maps/")`
  - `google.<tld>` o `www.google.<tld>` con `path == "/maps" || strings.HasPrefix(path, "/maps/")` (bloqueando `/maps-phishing` o rutas ajenas a Maps)
- `business.Location` incorpora `MapsURL vo.MapsURL`, amplía el guarda vacío de `NewLocation` a `coords == nil && address == "" && relevantText == "" && mapsURL == ""`, y expone `EffectiveMapsURL() string` (nil-safe):
  - Prioriza `l.MapsURL` si está configurado; en caso contrario construye `https://www.google.com/maps/search/?api=1&query=<lat:.6f>,<lng:.6f>` cuando existan coordenadas; si no, retorna `""`.
- Tanto `ReadRepo.GetCustomerPortal` (`RF11`) como `wallet/google.Client` (`RF16`) reutilizan `EffectiveMapsURL()`, manteniendo una única fuente de verdad en el dominio.
- En `ProfileService.UpdateProfile`, si cambia `Address` o `EffectiveMapsURL()` (campos que residen en `LoyaltyObject` y no en `LoyaltyClass`), se notifica con `updateClassOnly = false` para sincronizar silenciosamente los pases Google Wallet existentes (sin consumir cuota push 3/24h).

### 2. Persistencia PostgreSQL (`migrations/00005_business_maps_url.sql`)
- Se agrega columna opcional `maps_url TEXT` en `businesses` con `CHECK (maps_url IS NULL OR (char_length(maps_url) <= 500 AND maps_url ~ '^https://'))`.
- Migración idempotente (`ADD COLUMN IF NOT EXISTS`, `DROP/ADD CONSTRAINT`) con `-- +goose Down` limpio.

### 3. Resolución Segura de Enlaces de Google Maps en Backend (`internal/infrastructure/maps`)
- Se define el puerto en el consumidor (`internal/application/business/service.go`): `MapsURLResolver` (`Resolve(ctx, vo.ResolvableMapsURL) (ResolvedMapsLocation, error)` con `Coordinates vo.Coordinates`, `MapsURL vo.MapsURL` canónico ≤ 500 runes y `SuggestedAddress string`), inyectado opcionalmente en `ProfileService` con degradación limpia (`ErrMapsResolverUnavailable` → `503`, `ErrMapsResolverUpstream` → `502`).
- Se expone `POST /api/v1/admin/business/location/resolve-maps-url` (rol `ADMIN`, protegido por `csrfMiddleware`, `mapsRL` dedicado de **15 req/min por IP** y `http.MaxBytesReader` ≤ **4 KiB**).
- El adaptador `internal/infrastructure/maps/resolver.go` se implementa en **Go stdlib puro (0 nuevas dependencias en `go.mod`)**:
  1. **Parseo local sin red primero:** si la URL ya contiene coordenadas (`!3d<lat>!4d<lng>` prioritario sobre `@<lat>,<lng>`, o query params `q`/`query`/`ll`/`center` o `/maps/search/<lat>,<lng>`), las extrae directamente sin abrir sockets.
  2. **Resolución HTTP explícita con blindaje Anti-SSRF (`RNF15`):** para enlaces cortos (`maps.app.goo.gl`, `goo.gl/maps/...`) o enlaces de lugar sin coordenadas en la URL inicial:
     - `http.Transport` con `Proxy: nil`, `TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}` y `DialContext` personalizado: exige `port == "443"`, resuelve DNS (`LookupIPAddr`), aplica `addr.Unmap()` (bloquea IPv4-mapped IPv6 como `::ffff:127.0.0.1`), valida que las IPs sean estrictamente públicas globales (rechazando loopback, RFC1918, `0.0.0.0/8`, link-local/metadata `169.254/16` y `fe80::/10`, CGNAT `100.64/10`, ULA `fc00::/7`, NAT64 `64:ff9b::/96` y `64:ff9b:1::/48`, documentación/benchmark `192.0.0/24`, `192.0.2/24`, `198.18/15`, `198.51.100/24`, `203.0.113/24`, `240/4`, `100::/64`, `2001:db8::/32`, multicast) y abre TCP directamente a la IP validada (mitiga **DNS rebinding**).
     - `CheckRedirect` devuelve `http.ErrUseLastResponse` para ejecutar un **bucle manual de máximo 3 saltos**:
       - En cada `3xx`, resuelve `Location` respecto a la URL actual.
       - Si `Location` apunta estrictamente a `https://consent.google.com` (sin puerto ni credenciales) con parámetro `continue`, extrae `continue` **sin realizar petición HTTP a `consent.google.com`** y valida ese destino con `vo.NewResolvableMapsURL`.
       - Valida todo siguiente destino contra `vo.NewResolvableMapsURL` (≤ 2048 runes, allowlist Google Maps).
       - **Cortocircuita inmediatamente** en cuanto un `Location` ya contenga coordenadas válidas, evitando saltos extra y pantallas de consentimiento.
       - Solo si tras el bucle o un `200 OK` aún no hay coordenadas en la URL, lee `≤ 64 KiB` del cuerpo.
  3. **Preservación canónica de `maps_url` (≤ 500 runes):**
     - Si el enlace original era un enlace corto válido (`maps.app.goo.gl/...`, ~38 chars) y se resolvió exitosamente a coordenadas válidas, se conserva ese enlace corto oficial como `maps_url` canónica (abre la ficha completa del negocio con fotos/horarios/reseñas sin superar nunca el límite de 500 runes).
     - Si el enlace era largo y cabe en ≤ 500 runes, se conserva limpio; si supera 500 runes, se normaliza a `https://www.google.com/maps/search/?api=1&query=<lat:.6f>,<lng:.6f>`.
  4. **Extracción opcional de dirección/nombre sugerido:** desde `/maps/place/<nombre>/` decodificado, sanitizado sin caracteres de control/BiDi y truncado a ≤ 200 runes.

### 4. Frontend Desacoplado (`web/src/lib/location/` + `LeafletMapPicker` con `React.lazy()`)
- **Abstracción de proveedor (`LocationSearchProvider` + `LocationMapPickerProps`):**
  - `web/src/lib/location/types.ts` define contratos 100% agnósticos al proveedor (`LocationCoordinates`, `LocationSuggestion`, `LocationSearchProvider`, `LocationMapPickerProps`, `MapsProviderKind = 'osm' | 'google'`), sin exponer ningún tipo de Leaflet.
  - `web/src/lib/location/osmProvider.ts` implementa el proveedor por defecto ($0) usando OpenStreetMap Nominatim (`search` con debounce ≥ 600 ms y espaciado mínimo ≥ 1100 ms, mínimo 3 chars, `AbortController`, conservando `Referer` según política de Nominatim; `reverseGeocode` bajo demanda al pulsar botón; degradación silenciosa si Nominatim falla o devuelve 429).
  - `web/src/lib/location/providerFactory.ts` lee `VITE_MAPS_PROVIDER` (`osm` por defecto; preparado para añadir `google` + `VITE_GOOGLE_MAPS_API_KEY` como nuevo adaptador sin modificar `AdminPage` ni el backend).
- **Mapa interactivo con code-splitting total (`React.lazy()`):**
  - Se añade **`leaflet`** (y `@types/leaflet` en `devDependencies`) exclusivamente dentro de `web/src/components/LeafletMapPicker.tsx` (importando `leaflet/dist/leaflet.css` **solo** dentro de ese módulo, con `map.remove()` en el cleanup de `useEffect` para React 19 `StrictMode`).
  - `web/src/components/LocationMapPicker.tsx` actúa como despachador agnóstico (`'osm'` → `React.lazy(() => import('./LeafletMapPicker'))`; futuro `'google'` → `React.lazy(() => import('./GoogleMapPicker'))`).
  - Los clientes (`/app`) y recepción (`/reception`) **nunca** descargan el JS ni el CSS de Leaflet.
  - Marcador SVG inline (`L.divIcon`) para evitar rutas rotas de assets PNG de Leaflet al compilar con Vite, y atribución oficial `© OpenStreetMap contributors`.
- **Portal del Cliente (`Mis Sellos`):**
  - `StampCardView` expone `Address` y `MapsURL` (efectivo).
  - `CustomerPortalPage` re-valida `isSafeGoogleMapsURL(card.MapsURL)` antes de renderizar el botón **"Cómo llegar"** (`target="_blank" rel="noopener noreferrer"`).

## Alternativas Consideradas

1. **Google Maps Platform (Places Autocomplete + Maps JS API) desde el día 1:**
   - *Pros:* búsqueda por nombre comercial excelente en LATAM.
   - *Contras:* exige habilitar billing en GCP, gestionar cuotas y API Keys restringidas. Al dejar la interfaz desacoplada en `web/src/lib/location/`, podremos activarlo más adelante como un adaptador adicional sin retrabajo.
2. **Resolver `maps.app.goo.gl` desde el navegador con `fetch()`:**
   - *Contras:* inviable por política CORS de Google (`maps.app.goo.gl` no expone `Access-Control-Allow-Origin`).
3. **Permitir cualquier URL `https://` en `maps_url`:**
   - *Contras:* abre vector de phishing / redirección maliciosa hacia los clientes desde **Mis Sellos** y **Google Wallet**. La allowlist estricta de hosts oficiales de Google Maps elimina ese riesgo.

## Consecuencias

- **Positivas:**
  - Costo operativo **$0** manteniendo excelente UX (pegar enlace de Google Maps + mapa con pin + buscador).
  - Migración futura a Google Maps Platform aislada en 1 adaptador frontend.
  - Los clientes ven la dirección y abren directo Google Maps (con la ficha oficial del negocio) tanto en **Mis Sellos** como en **Google Wallet**.
  - Cero nuevas dependencias en Go (`go.mod` intacto); una única dependencia madura y ligera en frontend (`leaflet`, lazy-loaded).
- **Trade-offs aceptados:**
  - Nominatim público tiene límite de 1 req/s y menor cobertura de nombres comerciales nuevos que Google Places; mitigado mediante debounce (550 ms), botón de pegado directo de enlaces de Google Maps y pin arrastrable en el mapa.
  - Al resolver enlaces cortos en backend, la URL canónica depende de que Google mantenga sus formatos estándar de redirect (`@lat,lng` / `!3d!4d`); si Google cambia o el enlace no apunta a un punto, se responde `422 MAPS_URL_UNRESOLVABLE` permitiendo colocar el pin manualmente.
