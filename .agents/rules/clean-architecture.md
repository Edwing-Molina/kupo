---
description: Reglas de Clean Architecture, dirección de dependencias y organización de paquetes en Go para cupones-app.
---

# Reglas de Clean Architecture (Go)

## 1. Regla de Dependencia

Las dependencias de imports **solo** pueden apuntar hacia el centro:

```text
cmd/ ──▶ internal/infrastructure/** ──▶ internal/application/** ──▶ internal/domain/**
```

- **`internal/domain/**`**: Solo librería estándar de Go (`errors`, `time`, `strings`, `fmt`, etc.). **Prohibido** importar `internal/application`, `internal/infrastructure`, `net/http`, `database/sql` o frameworks externos.
- **`internal/application/**`**: Puede importar únicamente `internal/domain/**` y librería estándar. Define casos de uso (comandos/queries), DTOs de entrada/salida y orquesta transacciones vía interfaces.
- **`internal/infrastructure/**`**: Implementa adaptadores concretos (handlers `net/http` con enrutamiento Go 1.23+, repositorios SQL/Redis, middlewares, clientes HTTP, carga de configuración).
- **`cmd/**`**: Únicamente composition root (inyección de dependencias manual, ciclo de vida del servidor y graceful shutdown). Sin lógica de negocio.

## 2. Go Idiomático en Clean Architecture

- **Interfaces en el consumidor**: Define interfaces pequeñas (1–3 métodos) donde se consumen (`domain` o `application`), nunca interfaces gigantes "por si acaso".
- **Acepta interfaces, retorna structs**: Los constructores (`NewRedeemCouponUseCase(...)`) reciben interfaces y devuelven punteros a structs concretos.
- **Sin DTOs de transporte en el dominio**: Los tags `json:"..."`, `db:"..."` o `validate:"..."` viven exclusivamente en `internal/infrastructure/**` (o structs de frontera).
- **Sin globals mutables**: Toda dependencia (DB, reloj `Clock`, generador de IDs, logger `log/slog`) se inyecta por constructor.
- **Errores con contexto**: Envuelve errores en capas exteriores con `fmt.Errorf("repo.Save: %w", err)` preservando errores centinela del dominio para `errors.Is` / `errors.As`.

## 3. Verificación Rápida de Fronteras

Antes de finalizar cualquier cambio, comprueba que:
1. Ningún archivo en `internal/domain/**` importe paquetes de `application`, `infrastructure` o `net/http`.
2. Ningún archivo en `internal/application/**` importe paquetes de `infrastructure` o drivers de base de datos.
3. Los handlers HTTP en `internal/infrastructure/**` solo decodifiquen entrada, invoquen un caso de uso y mapeen errores de dominio a códigos HTTP.
