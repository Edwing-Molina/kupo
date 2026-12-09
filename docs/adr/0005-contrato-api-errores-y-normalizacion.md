# 0005. Contrato API HTTP, Formato de Errores y Normalización de Datos

- **Estado:** Aceptado
- **Fecha:** 2026-12-08

## Contexto
El backend Go (`net/http` Go 1.23+) y el frontend React/TypeScript (`web/`) necesitan un contrato uniforme para respuestas de error, códigos de estado HTTP, paginación (`RF12`) y normalización de entradas críticas como teléfonos (`RF04`, `RF06`, `RF09`) y códigos de cupón (`RF07`–`RF10`), evitando inconsistencias entre handlers y falsos duplicados.

## Decisión

### 1. Formato Estándar de Errores JSON
Todas las respuestas de error (`4xx` y `5xx`) devolverán `Content-Type: application/json; charset=utf-8` con la siguiente estructura fija:

```json
{
  "error": {
    "code": "COUPON_EXHAUSTED",
    "message": "El cupón ha alcanzado su límite máximo de usos."
  }
}
```

- `code`: identificador estable en `SCREAMING_SNAKE_CASE` consumido por el frontend para mostrar mensajes localizados o acciones específicas.
- `message`: descripción legible para depuración/fallback, nunca exponiendo detalles internos de SQL, stack traces ni secretos (`RNF03`, `RNF05`).

### 2. Mapeo `Error de Dominio → HTTP Status`

| HTTP Status | Errores de Dominio / Infraestructura | Código JSON (`error.code`) |
| :--- | :--- | :--- |
| `400 Bad Request` | JSON malformado, body > 1 MiB, `Idempotency-Key` faltante | `BAD_REQUEST` |
| `401 Unauthorized` | `ErrUnauthorized`, credenciales inválidas, token expirado/inválido | `UNAUTHORIZED` |
| `403 Forbidden` | `ErrForbidden`, rol insuficiente, staff `INACTIVE` | `FORBIDDEN` |
| `404 Not Found` | `ErrCouponNotFound`, `ErrCustomerNotFound`, `ErrLoyaltyProgramNotConfigured` | `NOT_FOUND` / específico |
| `409 Conflict` | `ErrCouponCodeAlreadyExists`, `ErrPhoneAlreadyExists`, `ErrCouponExhausted`, `ErrCouponAlreadyRedeemedByUser`, `ErrStampDailyLimitReached`, conflicto de `Idempotency-Key` | `CONFLICT` / específico |
| `422 Unprocessable Entity` | `ErrInvalidCouponCode`, `ErrInvalidDiscount`, `ErrInvalidDateRange`, `ErrInvalidMaxUses`, `ErrCouponExpired`, `ErrCouponNotStarted`, `ErrCouponRevoked`, `ErrCurrencyMismatch`, `ErrMinOrderNotMet` | `UNPROCESSABLE_ENTITY` / específico |
| `429 Too Many Requests` | Límite de rate limiting excedido | `RATE_LIMITED` |
| `500 Internal Server Error` | Error inesperado no controlado (loggeado en `log/slog`, mensaje genérico) | `INTERNAL_ERROR` |

### 3. Normalización de Datos de Entrada
- **Teléfonos (`vo.Phone`):** Formato estándar **E.164** (`^\+[1-9]\d{7,14}$`, ej. `+529991234567`). Se eliminan espacios, guiones y paréntesis antes de validar; almacenamiento y búsqueda siempre en E.164 exacto.
- **Códigos de cupón (`coupon.CouponCode`):** `strings.TrimSpace` + `strings.ToUpper`, patrón `^[A-Z0-9_-]{3,32}$`.
- **Monedas (`vo.Currency`):** 3 letras mayúsculas ISO 4217 (`^[A-Z]{3}$`).
- **Fechas:** Entrada y salida JSON estrictamente en **RFC 3339 UTC** (`2026-12-08T18:30:00Z`).
- **Montos monetarios (`vo.Money`):** Enteros `int64` en unidades mínimas (centavos) tanto en dominio como en JSON (`order_amount: 10000` = `$100.00`).

### 4. Paginación en Listados (`RF12` y vistas paginadas)
Query params `limit` (por defecto `20`, máximo `100`) y `offset` (por defecto `0`, `>= 0`). Estructura de respuesta:

```json
{
  "items": [],
  "pagination": {
    "limit": 20,
    "offset": 0,
    "total": 42
  }
}
```

## Alternativas Consideradas
1. **RFC 9457 (`application/problem+json`):** Estándar robusto, pero añade campos (`type`, `instance`) innecesarios para una API privada/interna consumida por nuestro propio frontend React.
2. **Paginación basada en cursor:** Ideal para millones de registros con inserciones continuas, pero más compleja de implementar y mostrar en tablas administrativas iniciales; `limit/offset` con `max=100` es suficiente para v1.0.

## Consecuencias
- **Positivas:** Un único helper centralizado `writeError(w, err)` en `internal/infrastructure/http` mapea todos los errores de dominio con `errors.Is`; cero ambigüedad en el tipado TypeScript de `web/`.
- **Trade-offs:** Requiere que el frontend capture el código de país para formar teléfonos E.164 (por defecto `+52` configurable en UI).
