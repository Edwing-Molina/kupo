# 0001. Clean Architecture en Go 1.23+, Estructura de Paquetes y Monorepo

- **Estado:** Aceptado
- **Fecha:** 2026-12-08

## Contexto
**Kupo** es una aplicación web completa (Backend Go 1.23+ y Frontend React/TypeScript) para múltiples negocios físicos con programas de lealtad por sellos y cupones (`RF01`–`RF12`). Necesitamos una estructura de repositorio y paquetes que:
- Mantenga el dominio 100% desacoplado de HTTP, PostgreSQL y librerías externas (`RNF08`).
- Facilite desarrollo TDD rápido (tests de dominio/aplicación sin base de datos real).
- Permita evolucionar Frontend y Backend en sincronía en un solo repositorio.

## Decisión
Adoptar un **monorepo ligero** con **Clean Architecture** en el backend Go y el frontend en `web/`:

```text
cmd/api/                     # Composition root (DI manual, server, graceful shutdown)
migrations/                  # Migraciones SQL secuenciales para PostgreSQL
internal/
├── domain/                  # Entidades, Value Objects, errores centinela y puertos (cero deps externas)
│   ├── vo/                  # Value Objects compartidos: Money (int64), Currency (ISO 4217), Phone
│   ├── business/            # Business, Timezone (IANA)
│   ├── auth/                # StaffUser, Role, Claims (struct Go puro, sin tags JSON ni deps JWT)
│   ├── customer/            # Customer, QRToken
│   ├── loyalty/             # LoyaltyProgram, Stamp, StampExpiration
│   ├── coupon/              # Coupon, CouponCode, Discount, Redemption
│   └── clock/               # Interfaz Clock (Now() time.Time en UTC) e IDGenerator / TokenGenerator
├── application/             # Casos de uso (1 archivo/paquete por operación o módulo)
│   ├── auth/                # RegisterBusiness, Login, Refresh, ManageReceptionStaff
│   ├── customer/            # RegisterCustomer, LookupCustomer, GetCustomerPortal
│   ├── loyalty/             # ConfigureProgram, GrantStamp
│   └── coupon/              # CreateCoupon, ValidateCoupon, RedeemCoupon, RevokeCoupon, GetSummary
└── infrastructure/
    ├── config/              # Carga de variables de entorno
    ├── postgres/            # Pool pgx/v5, UnitOfWork/TxManager y repositorios SQL
    ├── security/            # Argon2id hasher y JWT signer/verifier
    └── http/                # net/http Go 1.23+ ServeMux, handlers, middlewares, DTOs JSON
web/                         # Frontend React + TypeScript (Vite + Tailwind CSS)
```

### Contratos de Puertos Clave (Definidos en el Consumidor)
- **`domain/clock.Clock`**: `Now() time.Time` (siempre retorna UTC).
- **`domain/clock.IDGenerator` / `TokenGenerator`**: Inyectable para UUIDs/ULIDs opacos (`qr_token`, códigos de cupón recompensa) evitando llamadas directas a `rand` en lógica crítica.
- **`application.TxManager`**: `WithinTx(ctx context.Context, fn func(ctx context.Context) error) error` para orquestar transacciones atómicas sin acoplar `application` a `pgx.Tx`.
- **Interfaces segregadas por consumidor (1–3 métodos):** Cada caso de uso en `internal/application/**` define las interfaces mínimas que requiere (ej. `CouponFinder`, `RedemptionRecorder`); un único struct de repositorio en `internal/infrastructure/postgres` implementa múltiples interfaces pequeñas.
- **Timeouts y Observabilidad HTTP (`cmd/api`):** `http.Server` configurado con `ReadHeaderTimeout: 5s`, `ReadTimeout: 10s`, `WriteTimeout: 15s`, `IdleTimeout: 60s`, logs JSON (`log/slog`) y endpoint `GET /healthz` (`200 OK`).
- **Portabilidad de Zonas Horarias (`RNF10`):** `cmd/api/main.go` importa `_ "time/tzdata"` para garantizar disponibilidad de la base de datos IANA en Windows y contenedores Linux mínimos (`scratch`/`distroless`).

## Alternativas Consideradas
1. **Dos repositorios separados (backend y frontend):** Mayor fricción de sincronización de contratos API y CI para un equipo de una sola persona.
2. **Arquitectura por capas técnicas planas (`models/`, `controllers/`):** Rompe el aislamiento del dominio y acopla reglas financieras a structs SQL/JSON.

## Consecuencias
- **Positivas:** Pruebas unitarias rápidas en `domain` y `application` con cobertura ≥ 90%/85%; dependencias apuntando estrictamente hacia adentro; fácil evolución futura de la mecánica de lealtad.
- **Trade-offs:** Mapeo explícito entre modelos de dominio y DTOs HTTP/SQL (más código explícito, cero "magia" oculta).
