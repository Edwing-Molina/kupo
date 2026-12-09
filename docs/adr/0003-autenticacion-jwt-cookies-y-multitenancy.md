# 0003. Autenticación JWT en Cookies `HttpOnly`, Argon2id y Aislamiento Multi-tenant

- **Estado:** Aceptado
- **Fecha:** 2026-12-08

## Contexto
Kupo gestiona tres roles (`ADMIN`, `RECEPTION`, `CUSTOMER`) en un entorno multi-negocio (`RF01`–`RF04`, `RNF03`–`RNF05`). Necesitamos proteger credenciales, sesiones web y garantizar que ningún `Administrador` ni operador de `Recepción` pueda consultar o modificar datos de otro negocio, ni que un `Cliente` pueda autoredimir cupones.

## Decisión

### 1. Hashing de Contraseñas (Argon2id)
- Usar **`golang.org/x/crypto/argon2`** (parámetros recomendados OWASP: `memory = 64 MiB`, `iterations = 3`, `parallelism = 2`, `salt = 16 bytes`, `keyLen = 32 bytes`) codificado en formato estándar PHC (`$argon2id$...`).
- Comparación en tiempo constante (`crypto/subtle.ConstantTimeCompare`).

### 2. Tokens JWT en Cookies `HttpOnly`
- **Access Token (JWT `HS256`):** TTL corto (**15 minutos**), firmado con secreto criptográfico ≥ 256 bits vía variable de entorno (`JWT_SECRET`). El verificador exige explícitamente `alg == "HS256"` (previniendo ataques `alg=none`). Claims mínimos: `sub` (`user_id`), `role` (`ADMIN`|`RECEPTION`|`CUSTOMER`), `bid` (`business_id`, vacío para `CUSTOMER`), `exp`, `iat`.
- **Refresh Token (opaco aleatorio 32 bytes):** TTL de **7 días**, almacenado **hasheado (SHA-256)** en `refresh_tokens` con **rotación en cada renovación**. Si se presenta un refresh token ya revocado (detección de reuso/robo), se revocan todos los `refresh_tokens` activos de ese `(user_id, user_type)`.
- **Transporte en cookies (mismo sitio):**
  - Frontend y API se sirven bajo el **mismo sitio** (reverse proxy `/api` → Go API en producción y proxy Vite en desarrollo), permitiendo mantener `SameSite=Lax` sin conflictos cross-domain.
  - `kupo_access`: `HttpOnly; Secure; SameSite=Lax; Path=/api/v1`
  - `kupo_refresh`: `HttpOnly; Secure; SameSite=Lax; Path=/api/v1/auth`
  - En desarrollo local HTTP, `Secure` es configurable por variable de entorno (`COOKIE_SECURE=false` solo en local).

### 3. RBAC, Revocación Inmediata y Aislamiento Multi-tenant
- Middleware `RequireAuth` valida el Access Token e inyecta `auth.Claims` (struct puro de dominio) en `r.Context()`.
- Middleware `RequireRole(...)` valida el rol antes de ejecutar el handler.
- Middleware **`RequireActiveStaff`**: En **todos** los endpoints de `ADMIN` y `RECEPTION` (lectura y escritura), verifica por clave primaria que el `staff_user` siga en estado `ACTIVE` (`SELECT status FROM staff_users WHERE id = $1`), garantizando bloqueo inmediato al desactivar una cuenta de Recepción (`RF03`).
- **Regla estricta de multi-tenancy:** Para `ADMIN` y `RECEPTION`, todo caso de uso recibe `business_id` exclusivamente desde `auth.Claims.BusinessID` (nunca desde parámetros URL o JSON).

### 4. Protección Web y CSRF (`RNF05`)
- **Defensa CSRF en mutaciones (`POST`/`PUT`/`PATCH`/`DELETE`):** Exigir `Content-Type: application/json` y validar `Origin` / `Sec-Fetch-Site` contra allowlist configurada (`ALLOWED_ORIGINS`).
- `http.MaxBytesReader` (1 MiB) en todo endpoint JSON.
- Respuestas genéricas en login fallido (`401 Unauthorized`, `"invalid credentials"`).
- Rate limiting por IP/identificador en `/api/v1/auth/login`, `/api/v1/auth/register/*`, `LookupCustomer` por teléfono y endpoints de validación/redención.

## Alternativas Consideradas
1. **JWT en `localStorage` + cabecera `Authorization`:** Expone los tokens a robo por XSS. Las cookies `HttpOnly` eliminan el acceso desde JavaScript.
2. **Sesiones 100% en PostgreSQL en cada request:** Sencillo para revocación inmediata, pero obliga a consultar BD en cada petición; JWT corto + verificación de estado de staff en mutaciones críticas ofrece mejor balance rendimiento/seguridad.

## Consecuencias
- **Positivas:** Protección sólida contra XSS y CSRF, aislamiento multi-tenant por diseño y revocación inmediata de cuentas de Recepción en lectura y escritura.
- **Trade-offs:** Requiere servir FE y API bajo el mismo sitio (reverse proxy) y manejar la rotación de refresh tokens en el cliente web.
