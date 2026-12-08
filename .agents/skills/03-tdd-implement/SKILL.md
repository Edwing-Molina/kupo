---
name: tdd-implement
description: >-
  Usar al implementar funcionalidades o corregir bugs en cupones-app siguiendo
  estrictamente TDD (Red-Green-Refactor) en Go con table-driven tests,
  cobertura por capa y detección de data races.
---

# Implementación TDD en Go (Red-Green-Refactor)

Implementa cada cambio de forma incremental empezando siempre por las pruebas y avanzando desde el centro hacia afuera.

## Orden de Implementación por Capas

1. **`internal/domain/**`** (prioridad 1): Value Objects, entidades, reglas de negocio y errores centinela.
2. **`internal/application/**`** (prioridad 2): Casos de uso con repositorios/relojes *fake* en memoria (sin DB real).
3. **`internal/infrastructure/**`** (prioridad 3): Handlers `net/http` (`httptest.NewRequest` / `httptest.NewRecorder`), repositorios reales y wiring en `cmd/`.

## Ciclo Estricto Red-Green-Refactor

1. **RED — Escribe el test primero**:
   - Usa **table-driven tests** (`tests := []struct{ name string; ... }{...}`) con `t.Run(tc.name, func(t *testing.T) { ... })`.
   - Marca helpers con `t.Helper()` y habilita `t.Parallel()` donde no haya estado compartido mutable.
   - Ejecuta `go test -race ./...` y confirma que el test **falla por la razón esperada**.
2. **GREEN — Implementación mínima**:
   - Escribe el código más simple e idiomático que haga pasar los tests.
   - Respeta `clean-architecture.md` y `domain-guardrails.md` (ej. sin `float64` para dinero, fechas en UTC).
   - Ejecuta `go test -race -cover ./...` y confirma que todo pasa.
3. **REFACTOR — Mejora sin romper tests**:
   - Elimina duplicación, clarifica nombres y revisa manejo de errores (`%w`).
   - Ejecuta `gofmt -s -w .` y vuelve a correr `go test -race -cover ./...`.

## Buenas Prácticas de Testing en Go

- Prefiere **fakes en memoria** pequeños implementando interfaces del consumidor antes que librerías complejas de mocking.
- Para concurrencia (ej. redención simultánea del último cupón), escribe tests con `sync.WaitGroup` + `go test -race` verificando que solo una goroutine tenga éxito y el resto reciba `ErrCouponExhausted`.
- En handlers HTTP, valida status code, `Content-Type`, cuerpo JSON y mapeo correcto de errores de dominio.

## Criterio de Salida
- Todos los criterios de aceptación cubiertos por tests.
- `gofmt -s -w .`, `go mod tidy` y `go test -race -cover ./...` ejecutados en verde.
- Listo para pasar a `04-qa-verify`.
