---
name: spec-requirements
description: >-
  Usar al iniciar una nueva funcionalidad o cambio de negocio en cupones-app
  para transformar requisitos ambiguos en una especificación funcional clara,
  invariantes de dominio, casos borde y criterios de aceptación verificables.
---

# Especificación de Requisitos (`cupones-app`)

Transforma una solicitud de negocio en una especificación precisa y testeable antes de diseñar o codificar.

## Flujo de Trabajo

### 1. Contexto y Alcance
- Define el **objetivo de negocio** en 1–2 frases.
- Lista explícitamente qué está **en alcance** y qué queda **fuera de alcance** (non-goals).

### 2. Actores y Flujos Principales
- Identifica quién interactúa (ej. Administrador de campañas, Cliente final, Servicio de Checkout).
- Describe el flujo feliz paso a paso.

### 3. Invariantes del Dominio de Cupones (Checklist Obligatorio)
Evalúa cada punto y documenta la regla exacta:
- **Formato de código**: longitud, normalización (mayúsculas/trim), unicidad.
- **Tipo de descuento**: porcentaje `(0, 100]` o monto fijo en unidades mínimas (`int64` + moneda ISO 4217). ¿Existe monto mínimo de compra o tope máximo de descuento?
- **Vigencia**: fechas de inicio y expiración en **UTC**, comportamiento exacto en los límites (`>= StartsAt`, `< ExpiresAt`).
- **Límites de uso**: máximo global (`MaxUses`), máximo por usuario, comportamiento al llegar a 0.
- **Concurrencia e idempotencia**: qué ocurre si dos peticiones intentan redimir el último cupón simultáneamente o se reintenta la misma redención.
- **Estado y ciclo de vida**: activo, pausado, expirado, agotado, revocado.

### 4. Contrato de Interfaz (Borrador)
Si expone HTTP (`net/http`), bosqueja:
- Método y ruta (ej. `POST /api/v1/coupons/{code}/redeem`).
- Payload de entrada/salida y códigos de estado esperados (`200`, `201`, `400`, `404`, `409`, `422`).

### 5. Criterios de Aceptación (Given / When / Then)
Redacta al menos:
- 1 escenario de flujo feliz.
- 3+ escenarios de error/borde (cupón expirado, agotado, monto inválido, redención concurrente).

## Criterio de Salida
La especificación está lista cuando cada criterio de aceptación puede convertirse directamente en un caso de prueba table-driven en `03-tdd-implement` sin ambigüedades pendientes. Si hay dudas críticas de negocio, pregunta al usuario antes de avanzar a `02-adr-design`.
