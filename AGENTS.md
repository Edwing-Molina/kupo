---
description: Orquestador principal de arquitectura, convenciones y ciclo de desarrollo para cupones-app (Go 1.23+ y Clean Architecture).
---

# cupones-app — Guía de Orquestación de Agentes

Aplicación web de gestión y redención de cupones desarrollada en **Go 1.23+** con `net/http` estándar (o framework Go compatible) siguiendo **Clean Architecture** y Go idiomático.

## 1. Stack y Comandos Clave

| Propósito | Comando |
| :--- | :--- |
| Sincronizar dependencias | `go mod tidy` |
| Formatear código | `gofmt -s -w .` |
| Análisis estático / lint | `golangci-lint run` |
| Tests con race detector y cobertura | `go test -race -cover ./...` |

- **Infraestructura de producción:** Backend en Google Cloud Run (Docker distroless, puerto vía env `PORT`), PostgreSQL en Neon (usando `pgx/v5` con connection pooler), Frontend en Cloudflare Pages.
- **Migraciones de BD:** `goose` (o `golang-migrate`) ejecutadas con conexión directa a Neon en GitHub Actions.

## 2. Mapa de Capas (Clean Architecture)

```text
cmd/                     # Entrypoints y composición de dependencias (DI manual)
internal/
├── domain/              # Entidades, Value Objects, errores de dominio y puertos (cero deps externas)
├── application/         # Casos de uso, DTOs y orquestación (depende solo de domain)
└── infrastructure/      # HTTP handlers (net/http), repositorios DB, clientes externos, config
```

> Regla de oro: las dependencias apuntan **siempre hacia adentro** (`infrastructure` → `application` → `domain`).

## 3. Reglas Activas (`.agents/rules/`)

- **[clean-architecture.md](.agents/rules/clean-architecture.md)**: Fronteras de capas, inversión de dependencias y estructura de paquetes Go.
- **[domain-guardrails.md](.agents/rules/domain-guardrails.md)**: Invariantes del dominio de cupones (dinero en enteros, fechas UTC, atomicidad, pureza).
- **[git-conventions.md](.agents/rules/git-conventions.md)**: Conventional Commits, ramas, PRs y checklist previo a commit.

## 4. Ciclo de Vida y Skills (`.agents/skills/`)

Activa la skill correspondiente según la fase de la tarea:

1. **`00-mentor-go`** — Mentoría de Go 1.23+ idiomático, revisión de diseño y patrones estándar.
2. **`01-spec-requirements`** — Especificación funcional, invariantes de cupones y criterios de aceptación.
3. **`02-adr-design`** — Decisiones de arquitectura (ADR), contratos de puertos/adaptadores y modelos.
4. **`03-tdd-implement`** — Implementación estricta Red-Green-Refactor con table-driven tests.
5. **`04-qa-verify`** — Verificación de calidad, cobertura, lint, race detector y reglas de arquitectura.
6. **`05-ci-release`** — Pipelines de GitHub Actions, `govulncheck`, versionado semántico y releases.

## 5. Subagentes Especializados (`.agents/agents/`)

Delega tareas focalizadas a estos roles cuando se requiera revisión profunda o verificación independiente:

- **`architect`** ([architect.md](.agents/agents/architect.md)): Valida ADRs, límites de Clean Architecture y diseño idiomático en Go.
- **`verifier`** ([verifier.md](.agents/agents/verifier.md)): Ejecuta la suite de verificación, audita cobertura y valida criterios de aceptación.
- **`security-auditor`** ([security-auditor.md](.agents/agents/security-auditor.md)): Audita seguridad web, race conditions de redención (doble uso), enumeración de códigos y CVEs.

## 6. Protocolo Operativo

1. **Antes de codificar**: Clarifica requisitos (`01-spec-requirements`) y documenta decisiones estructurales (`02-adr-design`).
2. **Durante la implementación**: Sigue TDD (`03-tdd-implement`) empezando por `internal/domain/**`, luego `internal/application/**` y finalmente `internal/infrastructure/**`.
3. **Antes de cerrar cualquier cambio**: Ejecuta `04-qa-verify` y garantiza que `gofmt`, `golangci-lint run` y `go test -race -cover ./...` pasen sin errores.
