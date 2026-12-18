# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS builder

WORKDIR /src

# Permite descargar automáticamente el toolchain declarado en go.mod si es posterior a 1.23.
ENV GOTOOLCHAIN=auto

# Capa cacheable de dependencias Go
COPY go.mod go.sum ./
RUN go mod download

# Código fuente del backend (excluyendo docs, frontend, .agents, etc. vía .dockerignore)
COPY cmd/ ./cmd/
COPY internal/ ./internal/

# Metadatos de versión inyectados en compilación
ARG APP_VERSION=dev
ARG GIT_COMMIT=none
ARG BUILD_DATE=unknown

# Compilación de binario estático optimizado para Linux / Cloud Run
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X cupones-app/internal/infrastructure/buildinfo.Version=${APP_VERSION} -X cupones-app/internal/infrastructure/buildinfo.Commit=${GIT_COMMIT} -X cupones-app/internal/infrastructure/buildinfo.BuildDate=${BUILD_DATE}" \
    -o /src/server ./cmd/api

# Imagen final mínima sin shell ni gestor de paquetes
FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY --from=builder --chown=nonroot:nonroot /src/server /app/server

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/app/server"]
