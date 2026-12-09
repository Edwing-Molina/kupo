# Guía de Configuración de Despliegue (Cloud Run + Neon + Cloudflare Pages)

Guía concisa de los **secrets** y **variables de entorno** necesarios para desplegar `cupones-app` de forma continua.

---

## 1. Secrets en GitHub Actions

Configúralos en **Settings → Secrets and variables → Actions → Repository secrets**:

### Base de datos (Neon PostgreSQL)

| Secret | Descripción | Formato / Ejemplo |
| :--- | :--- | :--- |
| `DIRECT_DATABASE_URL` | Conexión **directa** (sin `-pooler`) usada por `goose` para ejecutar migraciones en `deploy.yml`. | `postgresql://user:pass@ep-xxx.us-east-2.aws.neon.tech/neondb?sslmode=require` |
| `DATABASE_URL` | Conexión **pooled** (con `-pooler`) inyectada al servicio de Cloud Run en runtime. | `postgresql://user:pass@ep-xxx-pooler.us-east-2.aws.neon.tech/neondb?sslmode=require` |

### Autenticación en Google Cloud (elige **una** opción)

**Opción A — Workload Identity Federation (recomendado, sin llaves estáticas):**

| Secret | Descripción | Ejemplo |
| :--- | :--- | :--- |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | Recurso completo del proveedor WIF en GCP. | `projects/123456789/locations/global/workloadIdentityPools/github/providers/github-actions` |
| `GCP_SERVICE_ACCOUNT` | Correo de la Service Account con roles `Artifact Registry Writer`, `Cloud Run Admin` y `Service Account User`. | `github-deployer@mi-proyecto.iam.gserviceaccount.com` |

**Opción B — Service Account JSON (alternativa simple):**

| Secret | Descripción |
| :--- | :--- |
| `GCP_SA_KEY` | Contenido completo del archivo JSON de la Service Account (dejar vacíos `GCP_WORKLOAD_IDENTITY_PROVIDER` y `GCP_SERVICE_ACCOUNT`). |

### Destino en Google Cloud (Artifact Registry & Cloud Run)

| Secret | Descripción | Ejemplo |
| :--- | :--- | :--- |
| `GCP_PROJECT_ID` | ID del proyecto en Google Cloud. | `kupo-prod-123456` |
| `GCP_REGION` | Región de Artifact Registry y Cloud Run. | `us-central1` |
| `ARTIFACT_REGISTRY_REPO` | Nombre del repositorio Docker en Artifact Registry. | `kupo-backend` |
| `CLOUD_RUN_SERVICE` | Nombre del servicio en Cloud Run. | `kupo-api` |

### Configuración de la aplicación (inyectada a Cloud Run)

| Secret | Descripción | Ejemplo |
| :--- | :--- | :--- |
| `JWT_SECRET` | Secreto aleatorio de al menos 32 bytes para firmar JWT HS256 (`openssl rand -base64 48`). | `<clave-aleatoria-segura>` |
| `ALLOWED_ORIGINS` | Orígenes permitidos para CORS/CSRF separados por coma (sin `/` al final). | `https://kupo.pages.dev,https://app.tudominio.com` |

---

## 2. Variables en Google Cloud Run

El workflow [deploy.yml](.github/workflows/deploy.yml) inyecta automáticamente:

| Variable | Valor en producción | Notas |
| :--- | :--- | :--- |
| `PORT` | `8080` *(inyectada por Cloud Run)* | El binario escucha `:${PORT}` automáticamente. |
| `ENV` | `production` | Desactiva el permiso automático de `http://localhost:*` en CORS. |
| `COOKIE_SECURE` | `true` | Marca cookies de sesión con `Secure` y habilita HSTS. |
| `ENABLE_SWAGGER` | `false` | Mantiene `/docs` deshabilitado en producción. |
| `DATABASE_URL` | `secrets.DATABASE_URL` | Pool `pgx/v5` con `MaxConns: 10`, `MinConns: 0`, `MaxConnIdleTime: 5m`. |
| `JWT_SECRET` | `secrets.JWT_SECRET` | Clave de firma de sesiones. |
| `ALLOWED_ORIGINS` | `secrets.ALLOWED_ORIGINS` | Debe incluir el dominio exacto de Cloudflare Pages. |

- **Health check recomendado en Cloud Run:** `GET /health` (verifica conectividad con Neon y responde `200 OK` o `503 Service Unavailable`).
- **Endurecimiento opcional:** Si prefieres almacenar `DATABASE_URL` y `JWT_SECRET` en **Google Secret Manager**, reemplaza esas dos líneas de `env_vars:` en `deploy.yml` por `secrets: |` apuntando a tus secretos de Secret Manager (`DATABASE_URL=kupo-database-url:latest`).

---

## 3. Configuración del Frontend en Cloudflare Pages

Configura el proyecto en **Cloudflare Dashboard → Workers & Pages → Create → Pages**:

| Campo | Valor |
| :--- | :--- |
| **Root directory** | `web` |
| **Build command** | `npm run build` |
| **Build output directory** | `dist` |
| **Node.js version** (`NODE_VERSION`) | `22` |

### Variables de entorno en Cloudflare Pages

Configúrala en **Settings → Environment variables** (Production y Preview):

| Variable | Valor | Descripción |
| :--- | :--- | :--- |
| `API_URL` | `https://<tu-servicio>-<hash>.run.app` (o tu dominio custom `https://api.tudominio.com`) | URL base del backend en Google Cloud Run (sin barra final `/`). Usada en runtime por el proxy same-origin `web/functions/api/[[path]].ts`. |
| `VITE_API_URL` *(opcional)* | Igual que `API_URL` | Soportada como fallback por el proxy si decides definirla en su lugar. |

> **Cómo funciona el proxy same-origin (`web/functions/api/[[path]].ts`):** Todas las peticiones del frontend a `/api/*` son reenviadas desde el edge de Cloudflare hacia Google Cloud Run conservando `Cookie`, `Set-Cookie`, `Origin`, `Sec-Fetch-Site` e `Idempotency-Key`. Así las cookies `HttpOnly` con `SameSite=Lax` funcionan de forma nativa en Chrome, Safari y móviles sin requerir dominio propio ni `SameSite=None`. Recuerda incluir la URL de Cloudflare Pages (ej. `https://cupones-app.pages.dev`) en el secret `ALLOWED_ORIGINS` de GitHub Actions / Cloud Run.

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
