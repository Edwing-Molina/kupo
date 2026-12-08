---
name: ci-release
description: >-
  Usar al configurar o mantener pipelines de GitHub Actions, escaneos de
  vulnerabilidades, versionado semántico o publicación de releases para
  cupones-app.
---

# CI/CD y Releases (GitHub Actions + Go)

Estándar para integración continua, análisis de seguridad y publicación de versiones en `cupones-app`.

## 1. Pipeline de CI (`.github/workflows/ci.yml`)

El workflow debe ejecutarse en `push` a `main` y en todo `pull_request`:

- **Setup**: `actions/checkout@v4` y `actions/setup-go@v5` usando `go-version-file: go.mod` (Go 1.23+) con caché habilitada.
- **Jobs / Pasos obligatorios**:
  1. Verificar formato: `test -z "$(gofmt -s -l .)"`
  2. Verificar módulos: `go mod tidy && git diff --exit-code go.mod go.sum`
  3. Lint: `golangci/golangci-lint-action` ejecutando `golangci-lint run`
  4. Tests + Race + Cobertura: `go test -race -coverprofile=coverage.out -covermode=atomic ./...`
  5. Vulnerabilidades Go: `govulncheck ./...`
  6. Compilación verificada: `go build ./...`

## 2. Seguridad del Pipeline

- Fija permisos mínimos en el workflow (`permissions: contents: read`).
- Nunca imprimas secretos ni variables sensibles en logs.
- Usa `concurrency` con `cancel-in-progress: true` en PRs para evitar ejecuciones redundantes.

## 3. Checklist de Release (SemVer `vX.Y.Z`)

1. Confirmar que `main` tiene todos los checks de GitHub Actions en verde.
2. Verificar que `go test -race -cover ./...` y `govulncheck ./...` pasan localmente.
3. Determinar el incremento SemVer según Conventional Commits:
   - `BREAKING CHANGE` / `!` → **MAJOR**
   - `feat` → **MINOR**
   - `fix` / `perf` / `security` → **PATCH**
4. Actualizar `CHANGELOG.md` (o generar release notes en GitHub Releases).
5. Crear y publicar tag anotado:
   ```bash
   git tag -a vX.Y.Z -m "Release vX.Y.Z"
   git push origin vX.Y.Z
   ```

## Verificación
- Valida sintaxis YAML del workflow antes de hacer push.
- Confirma que ningún check obligatorio esté omitido o marcado con `continue-on-error: true`.
