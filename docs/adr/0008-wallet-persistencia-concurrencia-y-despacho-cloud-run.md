# 0008. Persistencia Wallet, Concurrencia de Cuotas, Despacho en Cloud Run y Job de Vencimientos

- **Estado:** Aceptado
- **Fecha:** 2026-12-28

## Contexto
Las funcionalidades Wallet de Kupo v2.0 (`RF14`, `RF17`, `RF18`, `RF19`) operan sobre **Google Cloud Run** (stateless, múltiples réplicas posibles, `WriteTimeout: 15s`) y **PostgreSQL (Neon)**, con requisitos estrictos de concurrencia y resiliencia (`RNF02`, `RNF05`, `RNF06`, `RNF11`, `RNF12`):
- Limitar a **10 dispositivos registrados por pase** en Apple PassKit sin race conditions.
- Garantizar la **cuota compartida de máximo 3 notificaciones `TEXT_AND_NOTIFY` cada 24h por `LoyaltyObject`** entre eventos en vivo (`RF18`) y alertas de vencimiento (`RF19`), evitando TOCTOU.
- Garantizar idempotencia *at-most-once* en alertas de cupones próximos a vencer (`RF19`) ejecutables en lotes acotados sin superar `WriteTimeout`.
- Evitar OOM/fan-out descontrolado en eventos de negocio (`RF05`, `RF07`, `RF10`, `RF14`) y evitar pérdidas silenciosas por CPU throttling en Cloud Run.
- Corregir el bucket único de `RateLimiter` cuando la app corre detrás de proxy confiable (Cloud Run / Cloudflare).

## Decisión

### 1. Migración SQL (`migrations/00003_wallet_and_business_location.sql`, formato `goose`)
La migración incluye directivas `-- +goose Up` y `-- +goose Down` (con rollback completo en orden inverso de dependencias: `wallet_notifications` → `wallet_push_quota_logs` → `apple_pass_registrations` → `wallet_passes` → `ALTER TABLE businesses DROP COLUMN ...`).

1. **Extensión de `businesses` (`RF14`):**
   - `latitude DOUBLE PRECISION`
   - `longitude DOUBLE PRECISION`
   - `address TEXT`
   - `relevant_text TEXT`
   - `brand_color CHAR(7)`
   - Constraints:
     - `CHECK ((latitude IS NULL) = (longitude IS NULL))`
     - `CHECK (latitude IS NULL OR (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180))`
     - `CHECK (address IS NULL OR char_length(address) <= 200)`
     - `CHECK (relevant_text IS NULL OR char_length(relevant_text) <= 120)`
     - `CHECK (brand_color IS NULL OR brand_color ~ '^#[0-9A-F]{6}$')`

2. **Tabla `wallet_passes` (`RF15`, `RF16`, `RF17`, `RF18`):**
   - `id UUID PRIMARY KEY`
   - `business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE`
   - `customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE`
   - `platform TEXT NOT NULL CHECK (platform IN ('APPLE', 'GOOGLE'))`
   - `serial_number UUID NOT NULL UNIQUE`
   - `auth_token_salt BYTEA`
   - `google_object_id TEXT UNIQUE`
   - `last_event_message TEXT NOT NULL DEFAULT ''`
   - `updated_at TIMESTAMPTZ NOT NULL`
   - `created_at TIMESTAMPTZ NOT NULL`
   - Constraints de coherencia por plataforma:
     - `CONSTRAINT uq_wallet_passes_biz_cust_platform UNIQUE (business_id, customer_id, platform)`
     - `CONSTRAINT chk_wallet_passes_apple_salt CHECK (platform <> 'APPLE' OR (auth_token_salt IS NOT NULL AND octet_length(auth_token_salt) >= 16))`
     - `CONSTRAINT chk_wallet_passes_google_obj CHECK ((platform = 'GOOGLE' AND google_object_id IS NOT NULL) OR (platform = 'APPLE' AND google_object_id IS NULL))`
   - Índice: `(business_id, platform)` para fan-out acotado y consultas del job `RF19`.

3. **Tabla `apple_pass_registrations` (`RF17`):**
   - `wallet_pass_id UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE`
   - `device_library_id TEXT NOT NULL CHECK (device_library_id ~ '^[A-Za-z0-9_-]{1,128}$')`
   - `push_token TEXT NOT NULL CHECK (push_token ~ '^[0-9A-Fa-f]{32,256}$')`
   - `created_at TIMESTAMPTZ NOT NULL`
   - `updated_at TIMESTAMPTZ NOT NULL`
   - `PRIMARY KEY (wallet_pass_id, device_library_id)`
   - Índice: `(device_library_id)` para `GET /devices/{deviceID}/registrations/{passTypeID}`.

4. **Tabla `wallet_push_quota_logs` (`RF18`, `RF19`):**
   - `id UUID PRIMARY KEY`
   - `wallet_pass_id UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE`
   - `reason TEXT NOT NULL`
   - `created_at TIMESTAMPTZ NOT NULL`
   - Índice: `(wallet_pass_id, created_at DESC)` para contar envíos en las últimas 24 horas.

5. **Tabla `wallet_notifications` (`RF19`):**
   - `id UUID PRIMARY KEY`
   - `wallet_pass_id UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE`
   - `coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE`
   - `notification_type TEXT NOT NULL CHECK (notification_type IN ('COUPON_EXPIRING'))`
   - `status TEXT NOT NULL CHECK (status IN ('PENDING', 'SENT', 'FAILED'))`
   - `created_at TIMESTAMPTZ NOT NULL`
   - `sent_at TIMESTAMPTZ`
   - `CONSTRAINT uq_wallet_notifications_pass_coupon_type UNIQUE (wallet_pass_id, coupon_id, notification_type)`

### 2. Concurrencia Atómica en PostgreSQL
- **Límite de 10 dispositivos Apple (`RF17`):** En transacción, `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE` → si `device_library_id` ya existe hace `UPDATE push_token, updated_at` (`200 OK`); si es nuevo y `COUNT(*) >= 10` retorna `ErrWalletDeviceLimitReached` (`409`); de lo contrario `INSERT` (`201 Created`).
- **Cuota compartida 3 push / 24h de Google Wallet (`RF18` + `RF19`):** En transacción, `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE` → `SELECT COUNT(*) FROM wallet_push_quota_logs WHERE wallet_pass_id = $1 AND created_at > $now - INTERVAL '24 hours'` → si `< 3`, inserta fila de reserva en `wallet_push_quota_logs` y hace `COMMIT`; si `>= 3`, retorna `ErrWalletPushQuotaExceeded` sin insertar. Esto elimina por completo la condición TOCTOU entre `RF18` y `RF19`.
- **Idempotencia *at-most-once* + cuota atómica en `RF19` (`ClaimExpiryNotification` en 1 sola transacción ACID):**
  Para eliminar cualquier fuga/quema fantasma de cuota Google bajo ejecuciones concurrentes de `RF19`, todo el reclamo ocurre en una única transacción serializada:
  1. `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE`.
  2. `INSERT INTO wallet_notifications (id, wallet_pass_id, coupon_id, notification_type, status, created_at) VALUES (..., 'COUPON_EXPIRING', 'PENDING', $now) ON CONFLICT (wallet_pass_id, coupon_id, notification_type) DO NOTHING RETURNING id`. Si no inserta fila → `COMMIT` y retornar `skipped_duplicate` (**cero consumo de cuota**).
  3. Si `platform == 'GOOGLE'`: contar `wallet_push_quota_logs` de las últimas 24h (`created_at > $now - INTERVAL '24 hours'`):
     - Si `count >= 3` → **`ROLLBACK`** (revirtiendo el `INSERT` en `wallet_notifications` para permitir reevaluación futura) y retornar `skipped_quota`.
     - Si `count < 3` → `INSERT INTO wallet_push_quota_logs` y **`COMMIT`**.
  4. Si `platform == 'APPLE'` → **`COMMIT`**.
  5. Fuera de la transacción, ejecutar la actualización/push externo (timeout ≤ 4 s) y actualizar `wallet_notifications` a `status = 'SENT'` (`sent_at = now`) o `status = 'FAILED'`.

### 3. Estrategia de Despacho `RF18` Compatible con Google Cloud Run
- Se implementa un **`BoundedDispatcher`** en `internal/infrastructure/wallet/dispatcher.go`:
  - Cola en memoria acotada (`queueSize = 256`) + pool fijo de **5 workers** concurrentes.
  - **Granularidad por pase:** En `NotifyBusinessPassesChanged`, se encola 1 tarea dedicada para `LoyaltyClass` (cuando aplica) y **1 tarea individual por cada pase activo** (lote acotado), aprovechando en paralelo los 5 workers con `context.WithTimeout(bgCtx, 5*time.Second)` independiente por pase (evitando que un lote grande aborte por timeout global).
  - Cada tarea usa un contexto desacoplado del request HTTP para no bloquear ni revertir el commit ACID de `RF05`/`RF06`/`RF07`/`RF09`/`RF10`/`RF14`.
  - Bajo backpressure (cola llena), descarta la tarea nueva con warning estructurado (`log/slog`) sin provocar OOM.
  - Durante `graceful shutdown` (`cmd/api/main.go`), se drena la cola con un timeout acotado (5 s) antes de cerrar el pool de PostgreSQL.
- **Consideración operativa Cloud Run:**
  - El `updated_at` del pase en PostgreSQL se marca inmediatamente de forma rápida y determinística; así, incluso si un push se pierde por reinicio de contenedor, la siguiente descarga PassKit siempre refleja el estado real.
  - En producción en Cloud Run, el servicio debe configurarse con **`--no-cpu-throttling`** (o CPU always allocated) en el workflow de despliegue para que los workers del dispatcher completen los envíos APNs/Google inmediatamente después de responder al cliente. En evoluciones futuras con alto volumen (> 10k pases por negocio), el puerto `AsyncDispatcher` permite sustituir la cola en memoria por **Cloud Tasks** o una tabla **Transactional Outbox** sin modificar `application/wallet` ni `domain/wallet`.

### 4. Job de Alertas de Vencimiento (`RF19`) y `WriteTimeout`
- `POST /api/v1/internal/jobs/expiring-coupons` acepta opcionalmente `{ "batch_size": 100 }` (default `100`, máximo `500`, `MaxBytesReader` ≤ 4 KiB).
- Autenticación: valida ausencia de cabeceras de navegador `Origin` y `Sec-Fetch-Site` (`403`), fail-closed `503` si `INTERNAL_JOB_SECRET == ""`, comparación constante de `sha256.Sum256` sobre `X-Internal-Job-Secret` (`401`).
- Procesamiento: presupuesto global de **10 segundos** (`context.WithTimeout`, dejando margen seguro bajo `WriteTimeout: 15s` de `http.Server`) con pool local de **5 workers** y timeout individual de **4 s** por llamada externa.

### 5. Extracción Segura de IP Cliente (`TRUST_PROXY` + `TRUSTED_PROXY_HOPS`) y Aislamiento de `RateLimiter`
- Se agregan `TRUST_PROXY` (`bool`, default `false`) y `TRUSTED_PROXY_HOPS` (`int >= 1`, default `1` para Google Cloud Run GFE directo; configurable a `2` detrás de Cloudflare + Cloud Run) en `config.Config`.
- Cuando `TRUST_PROXY=true`, `clientIP` divide `X-Forwarded-For`, valida cada elemento con `net/netip.ParseAddr` + `addr.Unmap().String()` (normalizando IPv4-mapped IPv6), y toma `addrs[len(addrs)-hops]` (derecha a izquierda, evitando spoofing del cliente en el primer elemento), usando `r.RemoteAddr` como fallback si la cabecera está vacía o es inválida. Cuando `TRUST_PROXY=false`, usa exclusivamente `r.RemoteAddr`.
- Se mantienen buckets aislados por superficie:
  - `authRL` para autenticación/registro/reset.
  - `opRL` para Recepción, emisión cliente Wallet y rutas mutables de `/api/v1/admin/*` (`RF05`, `RF07`, `RF10`, `RF14`).
  - **`passKitRL` dedicado** (separado de `opRL`) para `/api/v1/wallet/apple/v1/*`, más `logRL` (10 req/min) en `/log`.
  - `jobRL` (10 req/min) para `/api/v1/internal/jobs/*`.

## Alternativas Consideradas
1. **Transactional Outbox + Worker externo (Cloud Tasks / PubSub) desde el día 1:** Añade infraestructura adicional en GCP fuera del alcance actual de v2.0. Al abstraer `AsyncDispatcher` detrás de una interfaz en `application/wallet`, mantenemos simplicidad hoy y migración directa mañana.
2. **Contador de cuota Google Wallet en memoria:** Falla en Cloud Run multi-réplica o tras reinicios (scale-to-zero). Persistir `wallet_push_quota_logs` en PostgreSQL con `FOR UPDATE` garantiza exactitud global.

## Consecuencias
- **Positivas:** Integridad ACID total en límites de dispositivos, cuota Google 3/24h e idempotencia de alertas; memoria acotada anti-OOM; compatibilidad con `WriteTimeout: 15s` y Cloud Run; y `RateLimiter` real por usuario tras reverse proxy.
- **Trade-offs:** Requiere habilitar `--no-cpu-throttling` en Cloud Run (o aceptar que el siguiente pull actualice el pase si la instancia se congela justo tras el response) y programar el cron externo en Cloud Scheduler / GitHub Actions para `RF19`.
