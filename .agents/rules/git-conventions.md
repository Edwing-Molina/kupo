---
description: Convenciones de Git, ramas, Conventional Commits y flujo de Pull Requests para cupones-app con GitHub Actions.
---

# Convenciones de Git y Control de Versiones

## 1. Formato de Commits (Conventional Commits)

```text
<tipo>(<alcance>): <descripción imperativa en minúsculas>
```

- **Tipos permitidos**: `feat`, `fix`, `refactor`, `test`, `docs`, `chore`, `ci`, `perf`, `security`.
- **Alcances sugeridos**: `domain`, `app`, `http`, `db`, `ci`, `agents`, `deps`.
- **Reglas**:
  - Línea de asunto ≤ 72 caracteres, sin punto final.
  - Un commit = un cambio lógico y atómico que compila y pasa tests.
  - Breaking changes: añadir `!` tras el tipo/alcance y explicar en `BREAKING CHANGE:` en el cuerpo.

Ejemplos:
- `feat(domain): add percentage coupon discount calculation`
- `fix(db): enforce atomic usage increment on coupon redemption`
- `ci(github): add race detector and golangci-lint workflow`

## 2. Estrategia de Ramas

- `main`: rama de integración continua; protegida por checks obligatorios de GitHub Actions. **No despliega a producción automáticamente**; los despliegues de producción se disparan únicamente al generar un tag SemVer (`vX.Y.Z`) mediante [release-please.yml](../../.github/workflows/release-please.yml) y [deploy.yml](../../.github/workflows/deploy.yml).
- Ramas de trabajo:
  - `feat/<slug-corto>` — nueva funcionalidad
  - `fix/<slug-corto>` — corrección de bug
  - `refactor/<slug-corto>` — mejora interna sin cambio de comportamiento
  - `chore/<slug-corto>` — mantenimiento, CI o dependencias

## 3. Checklist Obligatorio antes de Commit / PR

1. `go mod tidy` (sin cambios pendientes inesperados en `go.mod`/`go.sum`).
2. `gofmt -s -w .` (código formateado al 100%).
3. `golangci-lint run` (cero warnings o errores).
4. `go test -race -cover ./...` (todos los tests en verde sin data races).
5. Verificar que **no** existan secretos, tokens, `.env` ni credenciales hardcodeadas en el diff.

## 4. Política de Releases y Deploy

- **No se libera ni despliega sin instrucción explícita del usuario.**
- El workflow [release-please.yml](../../.github/workflows/release-please.yml) opera exclusivamente por disparo manual (`workflow_dispatch`), **nunca** automáticamente al hacer merge a `main`, para evitar crear PRs de release en cada merge.
- Cuando el usuario indique expresamente que es momento de liberar, se dispara manualmente `Release Please` para generar la PR de versión y posteriormente el tag/deploy tras su aprobación.
