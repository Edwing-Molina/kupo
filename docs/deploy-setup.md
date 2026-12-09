# Guía de Configuración de Despliegue (Cloud Run + Neon + Cloudflare Pages)

Guía de la arquitectura de **despliegue continuo híbrido** activa en `cupones-app` en cada push/merge a `main`:

| Componente | Plataforma | Disparador automático |
| :--- | :--- | :--- |
| **CI (Lint, Tests, Seguridad, Docker)** | GitHub Actions ([ci.yml](../.github/workflows/ci.yml)) | Pull Requests y push a `main` |
| **Migraciones PostgreSQL (`goose`)** | GitHub Actions ([deploy.yml](../.github/workflows/deploy.yml)) | Push a `main` (o `workflow_dispatch`) |
| **Backend Go (`Dockerfile`)** | Google Cloud Run (Cloud Build integrado) | Push a `main` |
| **Frontend React + Proxy `/api/*`** | Cloudflare Pages (`Root directory: web`) | Push a `main` |

---

## 1. Secrets en GitHub Actions

Configúralos en **Settings → Secrets and variables → Actions → Repository secrets**:

| Secret | Obligatorio | Descripción |
| :--- | :--- | :--- |
| `DIRECT_DATABASE_URL` | **Sí** | Conexión **directa** de Neon (sin `-pooler`, con `?sslmode=require`) usada por `goose` en `deploy.yml`. |

---

## 2. Variables en Google Cloud Run (`kupo`)

Configúralas en **Google Cloud Console → Cloud Run → `kupo` → Edit & Deploy New Revision → Variables & Secrets**:

| Variable | Valor en producción | Notas |
| :--- | :--- | :--- |
| `PORT` | `8080` *(inyectada por Cloud Run)* | No hace falta definirla manualmente; el binario escucha `:${PORT}`. |
| `ENV` | `production` | Desactiva el permiso automático de `http://localhost:*` en CORS. |
| `COOKIE_SECURE` | `true` | Marca cookies `HttpOnly` con `Secure` y habilita HSTS. |
| `ENABLE_SWAGGER` | `false` | Mantiene `/docs` deshabilitado en producción. |
| `DATABASE_URL` | URL **pooled** de Neon (`-pooler`) | Pool `pgx/v5` con `MaxConns: 10`, `MinConns: 0`, `MaxConnIdleTime: 5m`. |
| `JWT_SECRET` | Secreto aleatorio ≥ 32 bytes | Clave de firma HS256 para sesiones. |
| `ALLOWED_ORIGINS` | `https://kupo.pages.dev` | Sin `/` al final; acepta varios orígenes separados por coma. |

- **Health check:** `GET /health` verifica conectividad con Neon y responde `200 OK` (`{"status":"ok","db":"up"}`) o `503 Service Unavailable`.

---

## 3. Configuración en Cloudflare Pages (`kupo`)

Configurado en **Cloudflare Dashboard → Workers & Pages → `kupo`**:

| Campo | Valor |
| :--- | :--- |
| **Production branch** | `main` |
| **Root directory (Path)** | `web` |
| **Build command** | `npm run build` |
| **Build output directory** | `dist` |
| **Node.js version** (`NODE_VERSION`) | `22` |

### Variables de runtime (**Settings → Variables and Secrets → Production**)

| Variable | Valor | Descripción |
| :--- | :--- | :--- |
| `API_URL` | `https://kupo-489055367021.us-south1.run.app` | URL de Google Cloud Run (sin `/` al final). Usada por el proxy same-origin `web/functions/api/[[path]].ts`. |

> **Proxy same-origin (`web/functions/api/[[path]].ts`):** Reenvía `/api/*` desde Cloudflare Pages hacia Cloud Run conservando `Cookie`, múltiples `Set-Cookie`, `Origin`, `Sec-Fetch-Site` e `Idempotency-Key`, permitiendo que las cookies `HttpOnly` + `SameSite=Lax` funcionen en Chrome, Safari y móviles sin dominio personalizado.

---

## 4. Comandos útiles en desarrollo local

```bash
# 1. Levantar PostgreSQL local
docker compose up -d

# 2. Instalar goose (una sola vez)
go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

# 3. Ejecutar migraciones usando la URL directa
goose -dir migrations postgres "$DIRECT_DATABASE_URL" up

# 4. Iniciar la API
go run ./cmd/api
```
