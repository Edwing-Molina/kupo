# Guía de Configuración de Despliegue (Cloud Run + Neon + Cloudflare Pages)

Guía de la arquitectura de **despliegue controlado por liberación con tags SemVer (`vX.Y.Z`)** activa en `cupones-app` (sin ramas adicionales). Ningún merge a `main` toca producción; **Base de Datos, Backend y Frontend** se despliegan **únicamente** cuando se genera una versión:

| Componente | Plataforma | Disparador |
| :--- | :--- | :--- |
| **CI (Lint, Tests, Seguridad, Frontend, Docker)** | GitHub Actions ([ci.yml](../.github/workflows/ci.yml)) | Pull Requests y push a `main` |
| **Versionado SemVer y Tag (`vX.Y.Z`)** | GitHub Actions ([release-please.yml](../.github/workflows/release-please.yml)) | Exclusivamente manual (`workflow_dispatch`) |
| **Migraciones PostgreSQL (`goose`)** | GitHub Actions ([deploy.yml](../.github/workflows/deploy.yml)) | Al publicar release (`Release Please` → `workflow_call`) o `workflow_dispatch` |
| **Backend Go (`Dockerfile`)** | Google Cloud Run (Cloud Build integrado) | **Nuevo tag Git** (`^v[0-9]+\.[0-9]+\.[0-9]+$`) |
| **Frontend React + Proxy `/api/*`** | Cloudflare Pages (`Root directory: web`) | **Deploy Hook** disparado por [deploy.yml](../.github/workflows/deploy.yml) al generar el release |

---

## Flujo Completo de Liberación (Solo por Tags `vX.Y.Z`)

1. **Desarrollo diario (`feat/*`, `fix/*` → PR → merge a `main`):**
   - Solo corre [ci.yml](../.github/workflows/ci.yml).
   - **No** corren migraciones en Neon, **no** se despliega Cloud Run y **no** se actualiza producción en Cloudflare Pages.
2. **Paso 1 de Release — Crear PR de versión:**
   - Disparar manualmente **Actions → Release Please → Run workflow (`main`)**.
   - Genera la PR `chore(main): release X.Y.Z` con `CHANGELOG.md`, `.release-please-manifest.json` y `web/package.json`.
   - Hacer **Squash and merge** en `main` (todavía no toca producción).
3. **Paso 2 de Release — Crear Tag `vX.Y.Z` y Desplegar:**
   - Disparar manualmente **Actions → Release Please → Run workflow (`main`)** una segunda vez.
   - Crea el tag **`vX.Y.Z`** y el GitHub Release:
     - **Google Cloud Build / Cloud Run** detecta el nuevo tag `vX.Y.Z` y despliega el backend Go.
     - **[deploy.yml](../.github/workflows/deploy.yml)** ejecuta en orden:
       1. **`migrate`**: Ejecuta `goose up` contra Neon (`DIRECT_DATABASE_URL`).
       2. **`build-release`**: Valida la imagen Docker con `APP_VERSION=vX.Y.Z`.
       3. **`deploy-frontend`**: Invoca el **Deploy Hook** de Cloudflare Pages (`CLOUDFLARE_DEPLOY_HOOK_URL`) para desplegar el frontend en producción.

---

## 1. Secrets y Variables en GitHub Actions

Configúralos en **Settings → Secrets and variables → Actions**:

| Tipo | Nombre | Obligatorio | Descripción |
| :--- | :--- | :--- | :--- |
| Secret | `DIRECT_DATABASE_URL` | **Sí** | Conexión **directa** de Neon (sin `-pooler`, con `?sslmode=require`) usada por `goose` en `deploy.yml`. |
| Secret | `CLOUDFLARE_DEPLOY_HOOK_URL` | **Sí** | URL del Deploy Hook de Cloudflare Pages (creado sobre `main`) para publicar el FE solo cuando se genera un release. |
| Variable | `DEPLOY_ENABLED` | Opcional | Kill-switch global. Si se fija en `false`, `deploy.yml` omite migraciones, build y despliegue de FE. |

---

## 2. Configuración en Google Cloud Run / Cloud Build (`kupo`)

### Trigger por Tag SemVer (`^v[0-9]+\.[0-9]+\.[0-9]+$`)
En **Google Cloud Console → Cloud Build → Triggers** (o desde **Cloud Run → `kupo` → Edit trigger**):

1. Abre el trigger asociado al repositorio `Edwing-Molina/kupo`.
2. En **Event**: cambia de **Push to a branch** a **Push new tag**.
3. En **Source → Tag (regex)**: coloca **`^v[0-9]+\.[0-9]+\.[0-9]+$`** (o `^v.*$`).
4. Guarda los cambios.

> Con esto, los merges a `main` ya no disparan builds en Cloud Run; solo la creación del tag `vX.Y.Z` al liberar despliega el backend.

### Variables en Google Cloud Run (`kupo`)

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

> **Por qué usar Deploy Hook en Cloudflare Pages:** Cloudflare Pages no soporta disparadores nativos por tags de Git (`v*`). Desactivando los despliegues automáticos en `main` y disparando un **Deploy Hook** desde `deploy.yml` al generar el tag de release, mantienes tu proyecto actual sin crear ramas extra ni perder el proxy `/api/*`.

### Pasos en Cloudflare Dashboard (**Workers & Pages → `kupo` → Settings → Build**)

1. **Desactivar despliegues automáticos en `main`:**
   - Entra a **Branch control**.
   - Mantén **Production branch** en `main`.
   - Desactiva el interruptor **Enable automatic production branch deployments** (**Off**).
   - *(Opcional)* En **Preview deployments**, selecciona **None** si tampoco quieres builds automáticos en PRs.
   - Haz clic en **Save**.
2. **Crear el Deploy Hook:**
   - En la misma sección (**Settings → Build → Deploy hooks**), haz clic en **Add deploy hook**.
   - Nombre: `release-deploy` | Branch: `main` → **Save**.
   - Copia la URL generada y guárdala en GitHub como secret **`CLOUDFLARE_DEPLOY_HOOK_URL`**.

### Configuración de compilación

| Campo | Valor |
| :--- | :--- |
| **Production branch** | `main` *(con auto-deploy desactivado; disparado solo vía Deploy Hook al liberar)* |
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
