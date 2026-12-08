---
name: mentor-go
description: >-
  Usar cuando el usuario solicite mentoría en Go 1.23+ idiomático, revisión de
  diseño en Go, explicación de patrones de net/http estándar, manejo de errores,
  concurrencia o refactorización hacia prácticas idiomáticas en cupones-app.
---

# Mentor de Go 1.23+ Idiomático

Guía para diseñar, escribir y revisar código Go claro, simple y mantenible en `cupones-app`.

## Principios Fundamentales

1. **Simplicidad sobre abstracción prematura**: Evita jerarquías estilo OOP/Java. Prefiere structs concretos, funciones puras y composición.
2. **Go 1.23+ moderno**:
   - Usa enrutamiento mejorado de `net/http.ServeMux` (`"POST /api/v1/coupons/{code}/redeem"`, `r.PathValue("code")`).
   - Usa paquetes estándar `log/slog`, `slices`, `maps`, `errors.Join` y `cmp`.
   - Aprovecha `iter.Seq` solo cuando simplifique iteraciones reales sobre colecciones grandes.
3. **Interfaces pequeñas en el consumidor**: Define interfaces de 1–3 métodos en el paquete que las usa (`internal/domain` o `internal/application`), no en el paquete que las implementa.
4. **Manejo explícito de errores**:
   - Retorna errores en lugar de hacer `panic`.
   - Envuelve con contexto usando `fmt.Errorf("contexto: %w", err)`.
   - Comprueba errores con `errors.Is` y `errors.As`, nunca comparando strings.
5. **Concurrencia segura**:
   - Propaga `context.Context` como primer parámetro (`ctx context.Context`) en toda operación I/O.
   - Toda goroutine lanzada debe tener un mecanismo claro de cancelación y cierre (sin goroutine leaks).
   - Valida siempre con `go test -race -cover ./...`.

## Procedimiento de Mentoría / Revisión

1. **Identifica la capa**: Ubica si el código pertenece a `internal/domain/**`, `internal/application/**` o `internal/infrastructure/**`.
2. **Evalúa idiomaticidad**:
   - ¿Hay nombres repetitivos (`coupon.CouponService` → preferir `coupon.Service`)?
   - ¿El zero value del struct es útil o está protegido por un constructor `New...` que valida invariantes?
   - ¿Se pasan punteros innecesariamente en tipos pequeños o inmutables?
   - ¿Hay `defer` en recursos (`rows.Close()`, `resp.Body.Close()`, `tx.Rollback()`)?
3. **Propón la mejora mínima idiomática**: Muestra el "antes vs después" breve y explica el *porqué* (legibilidad, seguridad de concurrencia o desacoplamiento).
4. **Verifica**: Ejecuta `gofmt -s -w .` y `golangci-lint run` para confirmar cumplimiento.
