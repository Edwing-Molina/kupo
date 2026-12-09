# Kupo — Plataforma Multi-Negocio de Lealtad por Sellos y Cupones

**Kupo** es una aplicación web completa (**Frontend + Backend**) diseñada para que negocios físicos gestionen programas de lealtad basados en **sellos/visitas** y **cupones de descuento o recompensa**, con confirmación en mostrador mediante **código QR** o **teléfono E.164**.

Construida con **Go 1.27+ (`net/http` estándar)** siguiendo **Clean Architecture**, **PostgreSQL 16 (`pgx/v5`)**, **React 19 + TypeScript + Vite + Tailwind CSS v4** y verificación automatizada en **GitHub Actions**.

---

## Tabla de Contenidos

1. [Funcionalidades Principales](#funcionalidades-principales)
2. [Mockups de la Aplicación](#mockups-de-la-aplicación)
3. [Diagramas de Flujo](#diagramas-de-flujo)
4. [Arquitectura y Documentación](#arquitectura-y-documentación)
5. [Guía de Arranque Local](#guía-de-arranque-local)
6. [Comandos de Calidad y Pruebas](#comandos-de-calidad-y-pruebas)

---

## Funcionalidades Principales

Kupo opera bajo un modelo **multi-negocio (multi-tenant)** con aislamiento estricto por `business_id` y **3 roles cerrados**:

### 1. Administrador (`ADMIN`)
- **Registro autoservicio de negocio (`RF01`):** Crea su comercio físico (moneda ISO 4217 y zona horaria IANA, ej. `America/Merida`) y su cuenta inicial de Administrador de forma atómica.
- **Gestión de cuentas de Recepción (`RF03`):** Da de alta, lista y desactiva/reactiva operadores de mostrador de su negocio. Al desactivar una cuenta, sus sesiones se revocan y su acceso se bloquea de inmediato en lectura y escritura.
- **Programa de lealtad por sellos configurable (`RF05`):** Define la meta de sellos (`stamps_goal`), la recompensa al completarla (producto/servicio gratis, porcentaje o monto fijo), los días de vigencia del cupón premio, la vigencia opcional de los sellos (`DAYS`, `WEEKS`, `MONTHS`, `YEARS` o sin caducidad) y el límite anti-fraude de sellos por día según la zona horaria local del negocio.
- **Cupones flexibles e inmutables (`RF07`, `RF10`):** Crea cupones de campaña eligiendo el tipo de beneficio (`PERCENTAGE`, `FIXED_AMOUNT` en centavos `int64`, o `FREE_REWARD`), visibilidad pública (`is_public`) para clientes del negocio, compra mínima, tope máximo, usos globales y ventana de vigencia UTC. Los cupones son inmutables para preservar auditoría y pueden revocarse en cualquier momento.
- **Resumen e historial paginado (`RF12`):** Visualiza métricas clave (sellos otorgados, cupones totales/activos, redenciones totales) e historial de redenciones filtrable por código.

### 2. Recepción (`RECEPTION`)
- **Alta rápida e identificación en mostrador (`RF04`):** Registra clientes nuevos directamente en caja o los identifica escaneando su **código QR personal** con cámara web/móvil (con fallback inmediato por **teléfono E.164**).
- **Otorgamiento atómico de sellos (`RF06`):** Suma `+1 Sello` de forma idempotente (`Idempotency-Key`), validando el límite diario en la zona horaria del negocio. Al alcanzar la meta vigente, consume primero los sellos más próximos a vencer (**FEFO/FIFO**), conserva cualquier excedente y emite automáticamente un cupón personal de recompensa.
- **Validación y redención física confirmada (`RF08`, `RF09`):** Previsualiza el descuento exacto sin consumir usos y confirma la redención física de forma atómica e idempotente (1 uso por cliente, límite global `max_uses` protegido contra carreras concurrentes).

### 3. Cliente (`CUSTOMER`)
- **Cuenta global única con QR opaco (`RF04`, `RF11`):** Un solo registro (teléfono E.164 y/o correo + contraseña) le entrega un código QR personal basado en UUID opaco utilizable en todos los negocios afiliados a Kupo.
- **Portal Mobile-First (`RF11`):** Muestra su código QR (con modo pantalla completa para mostrador), sus tarjetas de sellos por negocio, sus cupones personales de lealtad, los cupones de campaña públicos vigentes de los negocios donde participa y su historial de canjes.

### Garantías Técnicas y de Seguridad
- **Sin `float64` para dinero:** Todos los montos y descuentos se procesan en unidades mínimas enteras (`int64`, centavos) con piso en `0` y aritmética libre de integer overflow.
- **Concurrencia real en PostgreSQL:** `SELECT ... FOR UPDATE` en redenciones y `pg_advisory_xact_lock` con canonicalización UUID en sellos.
- **Seguridad Web:** Contraseñas con **Argon2id** (semáforo anti-DoS), **JWT `HS256`** + Refresh Tokens rotativos con detección de reuso en cookies `HttpOnly; SameSite=Lax`, CSRF fail-closed, cabeceras `Cache-Control: no-store`/`CSP`/`HSTS`, consultas SQL 100% parametrizadas y `RateLimiter` acotado anti-OOM.

---

## Mockups de la Aplicación

### Portal del Cliente (`/app` — Mobile-first)
Tarjeta digital con QR personal, progreso visual de sellos por negocio y cupones disponibles (personales y públicos).

![Portal del Cliente — Kupo](docs/assets/mockups/01-customer-portal.jpg)

### Panel de Recepción (`/reception` — Mostrador)
Escáner QR por cámara con fallback por teléfono E.164, otorgamiento de sellos con confirmación inmediata y flujo `Validar → Confirmar Redención`.

![Panel de Recepción — Kupo](docs/assets/mockups/02-reception-desk.jpg)

### Panel de Administrador (`/admin` — Gestión del Negocio)
KPIs operativos, historial paginado de redenciones, configuración del programa de sellos, gestión de cupones y control de cuentas de Recepción.

![Panel de Administrador — Kupo](docs/assets/mockups/03-admin-dashboard.jpg)

---

## Diagramas de Flujo

### 1. Arquitectura General y Clean Architecture

```mermaid
flowchart LR
    subgraph Client["Navegador Web (React + TypeScript + Tailwind)"]
        Portal["Portal Cliente (/app)"]
        Recep["Panel Recepción (/reception)"]
        Admin["Panel Admin (/admin)"]
    end

    subgraph Backend["Backend Go 1.27+ (cmd/api)"]
        HTTP["infrastructure/http\nnet/http + CSRF + JWT + RBAC + RateLimit"]
        App["application/**\nCasos de Uso + TxManager + Puertos"]
        Domain["domain/**\nEntidades Puras + VO (int64, E.164, UTC)\nFEFO/FIFO + Reglas de Cupón"]
        PG["infrastructure/postgres\npgx/v5 SQL Parametrizado"]
        Sec["infrastructure/security\nArgon2id + JWT HS256"]
    end

    DB[("PostgreSQL 16\nMulti-tenant ACID")]

    Portal -->|HTTPS JSON + HttpOnly Cookies| HTTP
    Recep -->|HTTPS JSON + Idempotency-Key| HTTP
    Admin -->|HTTPS JSON + HttpOnly Cookies| HTTP

    HTTP --> App
    HTTP --> Sec
    App --> Domain
    PG -.implementa puertos.-> App
    PG --> DB
```

### 2. Flujo de Otorgamiento de Sellos y Recompensa Automática (`RF06` — FEFO/FIFO)

```mermaid
sequenceDiagram
    actor C as Cliente (QR / Teléfono)
    actor R as Recepción (Web)
    participant API as Backend Go (loyalty.Service)
    participant PG as PostgreSQL

    C->>R: Presenta QR personal o teléfono
    R->>API: POST /api/v1/reception/customers/lookup
    API-->>R: 200 OK (id, name, phone)

    R->>API: POST /api/v1/reception/stamps (Idempotency-Key)
    API->>PG: BEGIN TX + pg_advisory_xact_lock(business_id, customer_id)
    API->>PG: Verificar idempotency_key en stamps
    alt Reintento con misma Idempotency-Key
        PG-->>API: Sello existente (+ triggered_reward_coupon_id)
        API-->>R: 200 OK (respuesta idempotente sin duplicar sello)
    else Nueva visita
        API->>PG: Contar sellos del día local (rango UTC por zona IANA)
        alt Límite diario alcanzado
            API-->>R: 409 STAMP_DAILY_LIMIT_REACHED
        else Permitido
            API->>PG: INSERT stamp (expires_at UTC opcional)
            API->>PG: SELECT sellos vigentes ORDER BY expires_at ASC NULLS LAST
            alt active_stamps >= stamps_goal
                API->>PG: INSERT cupón personal (RWD-XXXXXXXX)
                API->>PG: UPDATE consumed_at en primeros N sellos (FEFO, conserva excedente)
                API->>PG: COMMIT
                API-->>R: 200 OK (+ reward_coupon emitido)
            else Aún no alcanza la meta
                API->>PG: COMMIT
                API-->>R: 200 OK (active_stamps / stamps_goal)
            end
        end
    end
```

### 3. Flujo de Validación y Redención Atómica de Cupones (`RF08`, `RF09`)

```mermaid
sequenceDiagram
    actor R as Recepción (Web)
    participant API as Backend Go (coupon.Service)
    participant PG as PostgreSQL

    R->>API: POST /api/v1/reception/coupons/validate (code, customer_id, order_amount)
    API->>PG: SELECT cupón + EXISTS redención previa del cliente
    API-->>R: 200 OK (Preview: discount_amount, final_amount sin consumir)

    R->>API: POST /api/v1/reception/coupons/redeem (Idempotency-Key)
    API->>PG: BEGIN TX (READ COMMITTED)
    API->>PG: SELECT ... FROM coupons ... FOR UPDATE (bloquea fila primero)
    API->>PG: Buscar redemptions por (business_id, idempotency_key)
    alt Replay idéntico
        API-->>R: 200 OK (devuelve redención original sin incrementar used_count)
    else Misma clave con otro payload
        API-->>R: 409 IDEMPOTENCY_CONFLICT
    else Redención nueva
        API->>API: Evaluar reglas de dominio (ACTIVE, vigencia UTC, moneda, mínimo, piso 0)
        API->>PG: INSERT redemptions (UNIQUE coupon_id, customer_id)
        API->>PG: UPDATE coupons SET used_count = used_count + 1 WHERE used_count < max_uses
        API->>PG: COMMIT
        API-->>R: 200 OK (redemption_id, discount_amount, final_amount)
    end
```

### 4. Flujo de Autenticación JWT en Cookies `HttpOnly` y Detección de Reuso (`RF02`, `RF03`)

```mermaid
flowchart TD
    A["POST /api/v1/auth/login/*"] --> B["Verificar Argon2id (con dummy hash anti-timing)"]
    B -->|Inválido o Staff INACTIVE| C["401 UNAUTHORIZED"]
    B -->|Válido| D["Emitir kupo_access (JWT HS256, 15m)\n+ kupo_refresh (SHA-256 en BD, 7d)"]
    D --> E["Request autenticado a /api/v1/*"]
    E --> F{"¿Rol ADMIN o RECEPTION?"}
    F -->|Sí| G["RequireActiveStaff: SELECT status FROM staff_users"]
    G -->|INACTIVE| H["403 FORBIDDEN (bloqueo inmediato)"]
    G -->|ACTIVE| I["Ejecutar Handler aislado a Claims.BusinessID"]
    F -->|Cliente| I
    E -->|Access expirado 401| J["POST /api/v1/auth/refresh (FOR UPDATE)"]
    J --> K{"¿Refresh ya revocado?"}
    K -->|Sí - Reuso detectado| L["RevokeAllForUser fuera de TX + 401"]
    K -->|No - Vigente| M["Revocar token viejo y emitir nuevo par"]
```

---

## Arquitectura y Documentación

```text
.
├── AGENTS.md                         # Orquestador de arquitectura y flujo de desarrollo
├── .agents/                          # Reglas, skills y subagentes especializados
├── .github/workflows/ci.yml          # CI completo: Go (lint, race, govulncheck) + Frontend
├── cmd/api/main.go                   # Composition root (DI manual + graceful shutdown)
├── migrations/                       # Migraciones SQL de PostgreSQL (esquema multi-tenant)
├── internal/
│   ├── domain/                       # Entidades puras, Value Objects y reglas de negocio
│   ├── application/                  # Casos de uso, TxManager, sesiones y read models
│   └── infrastructure/               # HTTP (net/http), PostgreSQL (pgx/v5), Argon2id/JWT
├── web/                              # Frontend React 19 + TypeScript + Vite + Tailwind v4
└── docs/
    ├── specs/ERS-IEEE830-Kupo.md     # Especificación de Requisitos IEEE 830-1998 (v1.1)
    ├── adr/                          # Architecture Decision Records (0001–0005)
    └── assets/mockups/               # Mockups visuales de la aplicación
```

- **Especificación ERS (IEEE 830):** [`docs/specs/ERS-IEEE830-Kupo.md`](docs/specs/ERS-IEEE830-Kupo.md)
- **Decisiones de Arquitectura (ADRs):** [`docs/adr/README.md`](docs/adr/README.md)

---

## Guía de Arranque Local

### Requisitos previos
- **Go 1.27+**
- **Node.js 22+** y **npm**
- **Docker** (para levantar PostgreSQL 16 con migraciones automáticas)

### 1. Levantar PostgreSQL 16
```bash
docker compose up -d
```
El contenedor aplica automáticamente [`migrations/000001_init_schema.up.sql`](migrations/000001_init_schema.up.sql) al inicializarse.

### 2. Configurar variables de entorno y arrancar el Backend Go
Copia [`.env.example`](.env.example) y exporta las variables en tu shell:

**PowerShell (Windows):**
```powershell
$env:HTTP_ADDR = ":8080"
$env:DATABASE_URL = "postgres://kupo:kupo_dev_password@localhost:5432/kupo?sslmode=disable"
$env:JWT_SECRET = "change-me-to-a-32-plus-byte-random-secret-key"
$env:COOKIE_SECURE = "false"
$env:ALLOWED_ORIGINS = "http://localhost:5173,http://localhost:8080"
$env:ENABLE_SWAGGER = "true"
go run ./cmd/api
```

**Bash (Linux/macOS):**
```bash
export HTTP_ADDR=":8080"
export DATABASE_URL="postgres://kupo:kupo_dev_password@localhost:5432/kupo?sslmode=disable"
export JWT_SECRET="change-me-to-a-32-plus-byte-random-secret-key"
export COOKIE_SECURE="false"
export ALLOWED_ORIGINS="http://localhost:5173,http://localhost:8080"
export ENABLE_SWAGGER="true"
go run ./cmd/api
```

### Probar el Backend por separado con Swagger UI v5 (OpenAPI 3.1.0)
Con `ENABLE_SWAGGER=true`, abre:
- **Swagger UI v5:** **http://localhost:8080/docs/**
- **Especificación OpenAPI 3.1.0:** **http://localhost:8080/docs/openapi.yaml**

> **Tip de pruebas con cookies `HttpOnly`:** Swagger UI ya incluye `credentials: 'include'`. Ejecuta `POST /api/v1/auth/register/business` → `POST /api/v1/auth/login/staff` y el navegador enviará automáticamente tus cookies `kupo_access` / `kupo_refresh` en todos los endpoints de Admin, Recepción y Cliente. En producción deja `ENABLE_SWAGGER=false` (valor por defecto).

### 3. Arrancar el Frontend React (Vite)
```bash
cd web
npm install
npm run dev
```
Abre **http://localhost:5173** en tu navegador (Vite reenvía `/api` y `/healthz` automáticamente hacia `http://localhost:8080`).

---

## Comandos de Calidad y Pruebas

| Capa | Propósito | Comando |
| :--- | :--- | :--- |
| Backend Go | Formatear código | `gofmt -s -w .` |
| Backend Go | Lint estático | `golangci-lint run` |
| Backend Go | Tests + Race Detector + Cobertura | `go test -race -cover ./...` |
| Backend Go | Auditoría de CVEs | `govulncheck ./...` |
| Frontend Web | Verificación estricta de tipos | `cd web && npm run typecheck` |
| Frontend Web | Compilación de producción | `cd web && npm run build` |
