# 0002. Modelo Relacional PostgreSQL (`pgx/v5`), Concurrencia e Idempotencia

- **Estado:** Aceptado
- **Fecha:** 2026-12-08

## Contexto
Kupo requiere persistencia multi-negocio en **PostgreSQL** (`RF01`–`RF12`, `RNF02`, `RNF04`, `RNF07`) garantizando:
- Cero doble redención bajo concurrencia (`max_uses` y 1 uso por cliente).
- Otorgamiento atómico e idempotente de sellos, límite diario según zona horaria IANA del negocio, vigencia opcional por sello y consumo FIFO/FEFO al alcanzar `stamps_goal`.
- Inmutabilidad de cupones tras su creación (salvo `ACTIVE → REVOKED`).
- Montos monetarios en enteros (`BIGINT` / `int64`) y marcas temporales en `TIMESTAMPTZ` (UTC).

## Decisión

### 1. Driver y Acceso a Datos
Usar **`github.com/jackc/pgx/v5`** (`pgxpool.Pool`) con **SQL parametrizado puro** (`$1, $2, ...`) y migraciones SQL versionadas en `migrations/`. Sin ORM.

### 2. Esquema Relacional Principal (Multi-tenant por `business_id`)

- **`businesses`**: `id (UUID PK)`, `name`, `currency (CHAR(3))`, `timezone (TEXT IANA)`, `created_at (TIMESTAMPTZ)`.
- **`staff_users`**: `id (UUID PK)`, `business_id (UUID FK)`, `name`, `email (TEXT UNIQUE)`, `password_hash`, `role ('ADMIN'|'RECEPTION')`, `status ('ACTIVE'|'INACTIVE')`, `created_at`.
- **`customers`**: `id (UUID PK)`, `name`, `phone (TEXT UNIQUE)`, `email (TEXT UNIQUE NULL)`, `password_hash (TEXT NOT NULL)`, `qr_token (UUID UNIQUE)`, `created_at`. *(En alta desde mostrador por Recepción, el cliente ingresa o recibe una contraseña inicial segura junto con su teléfono/correo).*
- **`business_customers`**: `business_id (UUID FK)`, `customer_id (UUID FK)`, `created_at (TIMESTAMPTZ)`, `PRIMARY KEY (business_id, customer_id)`. Registra la vinculación del cliente con un negocio (al ser dado de alta en mostrador, recibir su primer sello o redimir un cupón) para habilitar el listado de cupones públicos de campaña en `RF11`.
- **`refresh_tokens`**: `id (UUID PK)`, `user_id (UUID)`, `user_type ('STAFF'|'CUSTOMER')`, `token_hash (TEXT UNIQUE)`, `expires_at (TIMESTAMPTZ)`, `revoked_at (TIMESTAMPTZ NULL)`, `created_at (TIMESTAMPTZ)`. Índice: `(user_id, user_type) WHERE revoked_at IS NULL`.
- **`loyalty_programs`**: `business_id (UUID PK FK)`, `stamps_goal (INT CHECK (stamps_goal > 0))`, `reward_type ('PERCENTAGE'|'FIXED_AMOUNT'|'FREE_REWARD')`, `reward_value (BIGINT NULL)`, `reward_currency (CHAR(3) NULL)`, `reward_title (TEXT NULL)`, `reward_valid_days (INT CHECK (reward_valid_days > 0))`, `stamp_exp_value (INT NULL)`, `stamp_exp_unit ('DAYS'|'WEEKS'|'MONTHS'|'YEARS' NULL)`, `max_stamps_per_day (INT NULL CHECK (max_stamps_per_day IS NULL OR max_stamps_per_day >= 1))`, `updated_at`.
  - Constraint: `CHECK ((stamp_exp_value IS NULL) = (stamp_exp_unit IS NULL))` y `CHECK (stamp_exp_value IS NULL OR stamp_exp_value > 0)`.
- **`stamps`**: `id (UUID PK)`, `business_id (UUID FK)`, `customer_id (UUID FK)`, `granted_by_staff_id (UUID FK)`, `idempotency_key (TEXT)`, `expires_at (TIMESTAMPTZ NULL)`, `consumed_at (TIMESTAMPTZ NULL)`, `reward_coupon_id (UUID FK NULL)`, `triggered_reward_coupon_id (UUID FK NULL)` *(guarda el cupón emitido por la petición de este sello para respuestas idempotentes exactas incluso si el sello nuevo queda como excedente FEFO)*, `created_at (TIMESTAMPTZ)`.
  - Índice único: `UNIQUE (business_id, idempotency_key)`.
  - Índice diario sargable: `(business_id, customer_id, created_at)`.
  - Índice FEFO/FIFO vigente: `(business_id, customer_id, expires_at ASC NULLS LAST, created_at ASC) WHERE consumed_at IS NULL`.
- **`coupons`**: `id (UUID PK)`, `business_id (UUID FK)`, `customer_id (UUID FK NULL)` *(no nulo = cupón personal de lealtad)*, `code (TEXT)`, `is_public (BOOLEAN)`, `discount_type ('PERCENTAGE'|'FIXED_AMOUNT'|'FREE_REWARD')`, `discount_value (BIGINT NULL)`, `currency (CHAR(3) NULL)`, `reward_title (TEXT NULL)`, `min_order_amount (BIGINT DEFAULT 0 CHECK (min_order_amount >= 0))`, `max_discount_amount (BIGINT NULL CHECK (max_discount_amount IS NULL OR max_discount_amount > 0))`, `max_uses (INT CHECK (max_uses > 0))`, `used_count (INT DEFAULT 0 CHECK (used_count >= 0 AND used_count <= max_uses))`, `starts_at (TIMESTAMPTZ)`, `expires_at (TIMESTAMPTZ)`, `status ('ACTIVE'|'REVOKED')`, `created_at`.
  - Constraints: `CHECK (expires_at > starts_at)`, `CHECK (customer_id IS NULL OR is_public = FALSE)`, y coherencia por `discount_type` (`PERCENTAGE`: `discount_value BETWEEN 1 AND 100`; `FIXED_AMOUNT`: `discount_value > 0 AND currency IS NOT NULL`; `FREE_REWARD`: `reward_title IS NOT NULL AND length(trim(reward_title)) > 0`).
  - Índice único: `UNIQUE (business_id, code)`.
- **`redemptions`**: `id (UUID PK)`, `business_id (UUID FK)`, `coupon_id (UUID FK)`, `customer_id (UUID FK)`, `redeemed_by_staff_id (UUID FK)`, `idempotency_key (TEXT)`, `order_amount (BIGINT CHECK (order_amount >= 0))`, `discount_amount (BIGINT CHECK (discount_amount >= 0))`, `final_amount (BIGINT CHECK (final_amount >= 0))`, `currency (CHAR(3) NULL)`, `redeemed_at (TIMESTAMPTZ)`.
  - Índices únicos: `UNIQUE (coupon_id, customer_id)` y `UNIQUE (business_id, idempotency_key)`.

### 3. Estrategia de Concurrencia e Idempotencia

1. **Redención de Cupón (`RF09`):**
   - Dentro de una transacción `READ COMMITTED`:
   - (a) Bloquear **primero** la fila del cupón (por `id` o por `code` según entrada de `RF08`/`RF09`): `SELECT ... FROM coupons WHERE business_id = $1 AND (id = $2 OR code = $3) FOR UPDATE`. Esto serializa tanto carreras por el último cupón como reintentos concurrentes con la misma `Idempotency-Key`.
   - (b) Consultar `redemptions` por `(business_id, idempotency_key)`:
     - Si existe con el mismo `(coupon_id, customer_id, order_amount)`, devolverla (`200 OK`, idempotente).
     - Si existe con payload distinto, retornar `409 Conflict` (reuso inválido de clave).
   - (c) Validar dominio (estado `ACTIVE`, pertenencia si `customer_id != NULL`, vigencia UTC `[starts_at, expires_at)`, `used_count < max_uses`, moneda y `min_order_amount`).
   - (d) Insertar en `redemptions` (el índice `UNIQUE (coupon_id, customer_id)` garantiza 1 uso por cliente) y registrar membresía en `business_customers` (`ON CONFLICT DO NOTHING`).
   - (e) `UPDATE coupons SET used_count = used_count + 1 WHERE id = $1 AND used_count < max_uses`.
   - (f) `COMMIT`.

2. **Otorgamiento de Sello y Recompensa FIFO/FEFO (`RF06`):**
   - Dentro de una transacción:
   - (a) Adquirir `pg_advisory_xact_lock(hashtextextended(business_id || ':' || customer_id, 0))` para serializar sellos concurrentes del mismo cliente en el mismo negocio.
   - (b) Verificar `idempotency_key` en `stamps` por `(business_id, idempotency_key)`:
     - Si existe para el mismo `customer_id`, devolver resultado previo (incluyendo `triggered_reward_coupon_id` si esa petición generó recompensa).
     - Si existe para un `customer_id` distinto, retornar `409 Conflict`.
   - (c) Si `max_stamps_per_day` está configurado, calcular en Go el rango UTC `[dayStartUTC, dayEndUTC)` del día local usando `time.LoadLocation(business.Timezone)` y consultar de forma indexable: `WHERE business_id = $1 AND customer_id = $2 AND created_at >= $3 AND created_at < $4`.
   - (d) Insertar membresía en `business_customers` (`ON CONFLICT DO NOTHING`) e insertar el nuevo sello con `expires_at` en UTC según `stamp_exp_value`/`unit` (o `NULL`).
   - (e) Seleccionar sellos vigentes (`consumed_at IS NULL AND (expires_at IS NULL OR expires_at > $now)`) ordenados por `expires_at ASC NULLS LAST, created_at ASC`.
   - (f) Si `len(vigentes) >= stamps_goal`: generar cupón personal de lealtad (`max_uses = 1`, `is_public = FALSE`, `customer_id = customer.id`, `code = "RWD-" + <8 chars opacos aleatorios>` vía `TokenGenerator`), marcar `consumed_at = $now, reward_coupon_id = new_coupon_id` en los primeros `stamps_goal` sellos (conservando el excedente) y actualizar `triggered_reward_coupon_id = new_coupon_id` en el sello recién insertado.
   - (g) `COMMIT`.

## Alternativas Consideradas
1. **ORM (GORM / Ent):** Oculta bloqueos `FOR UPDATE`, advisory locks y consultas con `AT TIME ZONE`, dificultando el control estricto de concurrencia.
2. **Contador entero simple en lugar de tabla `stamps` por fila:** No permite vigencia individual configurable por sello ni consumo FIFO/FEFO.

## Consecuencias
- **Positivas:** Integridad ACID real en PostgreSQL, consultas auditables, cero race conditions en último cupón o doble sello, y soporte exacto de expiración individual de sellos.
- **Trade-offs:** Requiere mantener migraciones SQL y escribir pruebas de integración/concurrencia contra PostgreSQL además de los fakes en memoria.
