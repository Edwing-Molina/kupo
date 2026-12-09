# 0004. Frontend React + TypeScript (Vite + Tailwind CSS) y Flujo QR

- **Estado:** Aceptado
- **Fecha:** 2026-12-08

## Contexto
Kupo requiere una interfaz web responsive (`3.1.1`, `RNF09`) que atienda tres experiencias diferenciadas:
1. **Cliente (Mobile-first):** Mostrar QR personal en pantalla, ver tarjetas de sellos por negocio y cupones disponibles.
2. **Recepción (Móvil / Tablet / PC):** Escanear QR con cámara (o buscar por teléfono), otorgar sellos y confirmar redenciones.
3. **Administrador (Escritorio / Responsive):** Configurar negocio, programa de sellos, cuentas de Recepción, cupones e historial.

## Decisión

### 1. Stack y Ubicación en el Monorepo
- Crear la aplicación frontend en **`web/`** usando **React 18+**, **TypeScript**, **Vite** y **Tailwind CSS**.
- Comunicación exclusiva con el backend Go vía API REST (`/api/v1/...`) usando `fetch` con `credentials: "include"` (cookies `HttpOnly`).
- En desarrollo local, `vite.config.ts` configura proxy `/api` → `http://localhost:8080` para operar bajo el mismo origen sin fricción de cookies/CORS.

### 2. Estructura de Rutas por Rol
- `/login`, `/register/business`, `/register/customer` — Acceso y registro público.
- `/app/**` (`CUSTOMER`) — QR personal a pantalla completa, tarjetas de sellos, cupones personales + públicos y perfil.
- `/reception/**` (`RECEPTION`) — Escáner QR / búsqueda por teléfono, alta rápida de cliente, botón `+1 Sello` y flujo `Validar → Confirmar Redención`.
- `/admin/**` (`ADMIN`) — Configuración de sellos, gestión de Recepción, creación/revocación de cupones e historial paginado.

### 3. Manejo de Códigos QR
- **Generación (Portal Cliente):** Renderizado local en cliente (SVG/Canvas) a partir del `qr_token` (UUID/ULID opaco) devuelto por la API, sin depender de servicios externos.
- **Escaneo (Panel Recepción):** Acceso a cámara mediante librería ligera compatible con navegadores modernos (`html5-qrcode` o `@zxing/browser` bajo HTTPS), con **fallback inmediato** a campo de búsqueda por teléfono si el dispositivo no tiene cámara o el usuario niega el permiso.

### 4. Idempotencia desde Frontend y Contexto Seguro en Móvil
- Para acciones mutables críticas (`+1 Sello` y `Confirmar Redención`), el frontend genera un `crypto.randomUUID()` como `Idempotency-Key` al iniciar la intención del usuario, **conserva esa misma clave en reintentos por timeout o error de red** y solo genera un nuevo UUID cuando el usuario inicia una nueva operación distinta (deshabilitando el botón mientras la petición está en vuelo).
- Tanto `crypto.randomUUID()` como el acceso a la cámara para escanear QR requieren **contexto seguro (HTTPS)** en pruebas con teléfonos en red local (`localhost` o TLS local con `mkcert`).

## Alternativas Consideradas
1. **Go `html/template` + HTMX:** Menor tooling JS, pero menos cómodo para experiencias interactivas ricas con escáner de cámara QR y manejo de estado en tiempo real en Recepción.
2. **Next.js (SSR):** Agrega complejidad de servidor Node.js innecesaria para un panel autenticado respaldado por una API en Go.

## Consecuencias
- **Positivas:** Desarrollo rápido de UI responsive con Tailwind, tipado estricto en TypeScript y separación limpia entre SPA (`web/`) y API Go (`cmd/api`).
- **Trade-offs:** Requiere Node.js/npm para construir `web/` y añadir un job de CI en GitHub Actions cuando se inicialice el frontend.
