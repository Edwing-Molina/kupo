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
7. **`06-ux-ui`** — Diseño e implementación UX/UI mobile-first (canje/portal) y dashboard B2B.

## 5. Subagentes Especializados (`.agents/agents/`)

Delega tareas focalizadas a estos roles cuando se requiera revisión profunda o verificación independiente:

- **`architect`** ([architect.md](.agents/agents/architect.md)): Valida ADRs, límites de Clean Architecture y diseño idiomático en Go.
- **`verifier`** ([verifier.md](.agents/agents/verifier.md)): Ejecuta la suite de verificación, audita cobertura y valida criterios de aceptación.
- **`security-auditor`** ([security-auditor.md](.agents/agents/security-auditor.md)): Audita seguridad web, race conditions de redención (doble uso), enumeración de códigos y CVEs.

## 6. Protocolo Operativo por Fases (con V&V Obligatorio)

Toda nueva feature o cambio relevante sigue este flujo secuencial. **No se avanza a la siguiente fase sin completar la Verificación y Validación (V&V) de la fase actual** (y nunca se programa antes de cerrar y validar documentación y diseño):

1. **Fase 1 — Requisitos y ERS (`01-spec-requirements`)**
   - Actualizar el ERS (`docs/specs/ERS-IEEE830-Kupo.md`) y documentar cambios funcionales, invariantes de dominio, casos borde y criterios de aceptación.
   - **V&V de Fase 1:** Verificar consistencia y completitud frente al ERS vigente y validar alcance con el usuario antes de diseñar.
2. **Fase 2 — Diseño de Arquitectura, UML, Flujos, Mocks y ADRs (`02-adr-design`, `06-ux-ui`)**
   - Revisar los ADRs existentes en `docs/adr/` y redactar/actualizar los nuevos ADRs.
   - Elaborar diseños de arquitectura, diagramas UML, flujos y, cuando aplique cambio visual, mocks/wireframes (`docs/architecture/`, `docs/assets/mockups/`).
   - **V&V de Fase 2:** Verificar fronteras de Clean Architecture, guardrails y coherencia con ADRs previos (apoyándose en `architect`) y validar el diseño antes de pasar a código.
3. **Fase 3 — Codificación por Capas con TDD (`03-tdd-implement`, `06-ux-ui`)**
   - Implementar de adentro hacia afuera con commits atómicos: `internal/domain/**` → `internal/application/**` → `migrations/` + `internal/infrastructure/**` → `web/`.
   - **V&V de Fase 3:** Verificar adherencia estricta al diseño y ADRs, guardrails de dominio, `gofmt -s -w .` y `golangci-lint run`.
4. **Fase 4 — Pruebas y Auditoría (`04-qa-verify`)**
   - Ejecutar `go mod tidy`, `go test -race -cover ./...`, verificación de build/UI en frontend y revisión con `verifier` y `security-auditor`.
   - **V&V de Fase 4:** Validar umbrales de cobertura, cero regresiones y cumplimiento verificable de todos los criterios de aceptación del ERS.
5. **Fase 5 — Integración, Release y Deploy (`05-ci-release`)**
   - Pull Request con Conventional Commits y validación de pipelines de GitHub Actions.
   - **Política estricta de liberación:** **Nunca** liberar versiones, ejecutar `Release Please`, mergear PRs de release ni desplegar a producción hasta que el usuario lo indique explícitamente. `Release Please` solo se dispara de forma manual (`workflow_dispatch`).
   - **V&V de Fase 5:** Verificar CI/CD en verde y, cuando el usuario autorice liberar, validar migraciones y el comportamiento en el entorno desplegado.
