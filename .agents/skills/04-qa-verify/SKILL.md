---
name: qa-verify
description: >-
  Usar antes de finalizar una tarea, abrir un PR o dar por terminada una
  implementación en cupones-app para ejecutar las puertas de calidad: formato,
  lint, tests con race detector, cobertura y cumplimiento de Clean Architecture.
---

# Verificación de Calidad (QA Gate)

Ejecuta esta puerta de calidad antes de reportar una tarea como completada o crear un Pull Request.

## 1. Comandos de Verificación Obligatorios

Ejecuta en orden y detente si alguno falla:

1. **Dependencias limpias**:
   ```bash
   go mod tidy
   ```
2. **Formato estándar Go**:
   ```bash
   gofmt -s -w .
   ```
3. **Análisis estático (lint)**:
   ```bash
   golangci-lint run
   ```
4. **Tests con detector de race conditions y cobertura**:
   ```bash
   go test -race -cover ./...
   ```

## 2. Umbrales de Cobertura Objetivo

- `internal/domain/**`: **≥ 90%** (lógica pura, sin excusas para ramas sin cubrir).
- `internal/application/**`: **≥ 85%** (flujos felices y todos los errores de dominio).
- `internal/infrastructure/**`: cobertura en handlers HTTP (status codes y serialización) y adaptadores críticos.

## 3. Auditoría de Arquitectura y Guardrails

Verifica manualmente o mediante inspección de imports:
- [ ] `internal/domain/**` no importa `internal/application`, `internal/infrastructure`, `net/http` ni `database/sql`.
- [ ] `internal/application/**` no importa `internal/infrastructure`.
- [ ] No se usa `float64` para cálculos monetarios ni `time.Now()` sin abstracción en reglas de dominio.
- [ ] No existen `panic` en rutas de negocio ni errores ignorados (`_ = ...` sin justificación).
- [ ] Todos los criterios de aceptación de `01-spec-requirements` tienen evidencia en tests.

## 4. Delegación Especializada (Opcional / Recomendada en PRs Críticos)

- Delega a **`verifier`** (`.agents/agents/verifier.md`) para una verificación independiente de la suite y casos borde.
- Delega a **`security-auditor`** (`.agents/agents/security-auditor.md`) cuando el cambio toque endpoints HTTP, autenticación, SQL o lógica de redención de cupones.

## Reporte de Salida
Resume en formato breve: estado de cada comando (OK/FAIL), porcentaje de cobertura por paquete y cualquier hallazgo bloqueante o recomendación.
