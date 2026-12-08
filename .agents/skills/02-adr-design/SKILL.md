---
name: adr-design
description: >-
  Usar después de definir requisitos o ante decisiones arquitectónicas
  relevantes en cupones-app para redactar ADRs, definir fronteras de Clean
  Architecture, contratos de puertos/adaptadores y modelos de datos en Go.
---

# Diseño Arquitectónico y ADRs

Documenta decisiones técnicas clave y diseña las fronteras entre capas antes de escribir código de producción.

## Cuándo Crear un ADR
Crea un archivo en `docs/adr/NNNN-titulo-corto.md` cuando la decisión afecte:
- Persistencia, transacciones o estrategia de concurrencia (ej. lock optimista vs `SELECT ... FOR UPDATE`).
- Estructura de paquetes, puertos de dominio o contratos HTTP públicos.
- Adopción de librerías externas o cambios en `net/http` / middleware / autenticación.

## Plantilla de ADR (`docs/adr/NNNN-titulo.md`)

```markdown
# NNNN. Título de la Decisión

- **Estado**: Propuesto | Aceptado | Reemplazado
- **Fecha**: YYYY-MM-DD

## Contexto
Problema técnico o de negocio y restricciones (rendimiento, concurrencia, simplicidad Go).

## Decisión
Qué enfoque elegimos y por qué.

## Alternativas Consideradas
1. Opción A — pros / contras.
2. Opción B — pros / contras.

## Consecuencias
Impacto positivo, trade-offs aceptados y riesgos a mitigar.
```

## Diseño por Capas (Clean Architecture)

Antes de pasar a `03-tdd-implement`, define un mapa conciso de tipos e interfaces:

1. **`internal/domain/**`**:
   - Entidades y Value Objects (ej. `Coupon`, `CouponCode`, `Money`, `Discount`).
   - Errores centinela (`ErrCouponExpired`, `ErrCouponExhausted`, etc.).
   - Interfaces de puertos (ej. `CouponRepository`, `RedemptionRepository`, `Clock`).
2. **`internal/application/**`**:
   - Casos de uso (ej. `CreateCouponUseCase`, `RedeemCouponUseCase`).
   - Structs de `Input` / `Output` y manejo de transacciones/idempotencia.
3. **`internal/infrastructure/**`**:
   - Adaptadores HTTP (`net/http` Go 1.23+ `ServeMux`, decodificación JSON, mapeo de errores).
   - Adaptadores de persistencia (SQL parametrizado, migraciones, índices únicos).

## Validación
- Verifica que la dirección de dependencias sea estrictamente `infrastructure → application → domain`.
- Opcionalmente delega la revisión al subagente `architect` (`.agents/agents/architect.md`).
