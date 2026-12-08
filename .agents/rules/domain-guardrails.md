---
description: Guardrails e invariantes estrictas para la capa de dominio (internal/domain/**) en cupones-app.
---

# Guardrails de Dominio (`internal/domain/**`)

Aplica estas restricciones en todo archivo bajo `internal/domain/**`.

## 1. Pureza y Aislamiento

- **Cero dependencias externas**: No importar frameworks web, ORMs, drivers SQL, SDKs cloud ni paquetes de `internal/application` o `internal/infrastructure`.
- **Sin efectos secundarios ocultos**: No llamar directamente a `time.Now()` ni `rand` dentro de lógica de negocio crítica; recibir el instante `now time.Time` como parámetro o usar una interfaz `Clock` inyectable para determinismo en tests.
- **`context.Context`**: Permitido únicamente en firmas de puertos/repositorios, nunca almacenado dentro de structs de entidades.

## 2. Invariantes del Dominio de Cupones

- **Dinero y descuentos**:
  - **Nunca usar `float64`** para montos monetarios. Representar montos fijos en unidades mínimas enteras (`int64`, ej. centavos) junto con código de moneda ISO 4217 (`string`, ej. `"USD"`, `"MXN"`).
  - Descuentos porcentuales: validar rango estricto `(0, 100]` (o puntos básicos `int`, ej. `1500` = 15.00%).
  - El descuento aplicado nunca puede resultar en un monto final negativo (floor en `0`).
- **Códigos de cupón**:
  - Normalizar consistentemente (ej. `strings.TrimSpace` + `strings.ToUpper`) al construir el Value Object `CouponCode`.
  - Validar longitud mínima/máxima y caracteres permitidos en el constructor; no permitir entidades en estado inválido.
- **Vigencia temporal**:
  - Todas las fechas (`StartsAt`, `ExpiresAt`, `RedeemedAt`) se almacenan y comparan en **UTC** (`t.UTC()`).
  - Un cupón es inválido si `ExpiresAt` no es posterior a `StartsAt`.
- **Límites de uso y redención**:
  - `MaxUses > 0` (o valor explícito para ilimitado) y `UsedCount >= 0`, manteniendo siempre `UsedCount <= MaxUses`.
  - Las reglas de redención deben modelarse para soportar control de concurrencia optimista/pesimista en persistencia (ej. versión o estado explícito) evitando doble redención.

## 3. Manejo de Errores de Dominio

- Definir errores centinela descriptivos (ej. `ErrCouponNotFound`, `ErrCouponExpired`, `ErrCouponExhausted`, `ErrInvalidDiscount`, `ErrCouponAlreadyRedeemed`).
- Nunca usar `panic` para errores de negocio esperables; retornar `error` explícitamente.
