# 0009. Personalización Visual de Pases Wallet y Object Storage S3/R2 Optimizado (Go stdlib puro)

- **Estado:** Aceptado
- **Fecha:** 2026-12-28

## Contexto
En Kupo `v2.1` (`RF11`, `RF14`, `RF16`, `RF18`, `RF20`, `RNF13`), cada negocio necesita personalizar su tarjeta de Google Wallet y su tarjeta web con **logo propio**, **banner hero**, contador secundario de cupones al frente (`secondaryLoyaltyPoints`) y enlaces directos (`linksModuleData`), manteniendo:
1. **Costo $0 y mínima carga sobre el bucket:** Recomendación de **Cloudflare R2** ($0 egress, 10 GB, 1M PUT y 10M GET gratis/mes) con claves inmutables por hash SHA-256 + `Cache-Control: public, max-age=31536000, immutable` y máximo 2 objetos por negocio.
2. **Cero nuevas dependencias externas en `go.mod` (`RNF08`, `RNF13`):** Evitar arrastrar ~80 paquetes del AWS SDK v2 o librerías C/CGO de procesamiento de imágenes.
3. **Seguridad AppSec estricta:** Protección contra *decompression bombs*, SVG/XSS, EXIF/polyglots, SSRF, fuga de firmas SigV4 por redirecciones, OOM en Cloud Run distroless y CSRF en `multipart/form-data`.

## Decisión

### 1. Migración SQL (`migrations/00004_business_wallet_assets.sql`, formato `goose`)
Extensión de `businesses` (con `-- +goose Up` y `-- +goose Down`):
- `logo_url TEXT`
- `logo_object_key TEXT`
- `hero_image_url TEXT`
- `hero_object_key TEXT`
- Constraints de coherencia en pareja:
  - `CHECK ((logo_url IS NULL) = (logo_object_key IS NULL))`
  - `CHECK ((hero_image_url IS NULL) = (hero_object_key IS NULL))`
  - `CHECK (logo_url IS NULL OR char_length(logo_url) <= 500)`
  - `CHECK (hero_image_url IS NULL OR char_length(hero_image_url) <= 500)`

### 2. Frontera Clean Architecture y Puertos Pequeños
- **`internal/domain/business`:**
  - `AssetKind` (`AssetLogo = "logo"`, `AssetHero = "hero"`), `ParseAssetKind(raw string) (AssetKind, error)` → `ErrInvalidAssetKind`.
  - Extensión de `Business` con `LogoURL`, `LogoObjectKey`, `HeroImageURL`, `HeroObjectKey` (siempre de solo lectura en `RF14` `UpdateProfile`, mutables solo mediante métodos `SetAsset`/`ClearAsset` en `RF20`).
- **`internal/application/business`:**
  - Puertos pequeños definidos en el consumidor:
    - `AssetStorage` (`PutObject(ctx, key, contentType, cacheControl string, data []byte) (publicURL string, err error)`, `DeleteObject(ctx, key string) error`).
    - `ImageProcessor` (`Process(ctx context.Context, kind domainbusiness.AssetKind, raw []byte, bgHex string) (ProcessedImage, error)`).
    - `AssetRepository` (`GetByID`, `UpdateAsset`).
  - `ProfileService`: añade `UploadAsset(ctx, businessID, kind, rawBytes)` y `DeleteAsset(ctx, businessID, kind)` aplicando el orden seguro anti-corrupción:
    1. Procesar/validar imagen bajo semáforo (`ImageProcessor`).
    2. Construir clave inmutable `businesses/<businessID>/<kind>-<sha256_12>.<ext>`.
    3. Subir a S3/R2 **solo si** `newKey != oldKey` (deduplicación gratuita).
    4. Actualizar PostgreSQL (`UpdateAsset`).
    5. Borrar best-effort `oldKey` **solo si** `oldKey != "" && oldKey != newKey && strings.HasPrefix(oldKey, "businesses/"+businessID+"/")`.
    6. Notificar `notifier.NotifyBusinessPassesChanged(businessID, true)` (sincroniza `LoyaltyClass` Google en 1 llamada).
- **`internal/infrastructure/media` (Go stdlib puro):**
  - `Processor`: semáforo en canal bufferizado (`cap = 2` anti-OOM), validación `image.DecodeConfig` (`1..4096` px y `int64(w)*int64(h) <= 16_000_000`, únicamente `image/jpeg` e `image/png`), decodificación completa de píxeles (elimina EXIF/polyglots), recorte centrado y **resampling bilineal** implementado en Go stdlib puro:
    - `AssetLogo`: recorte cuadrado `1:1`, **sin upscaling** (escala hacia abajo solo si `> 660×660`); si detecta transparencia alfa real (`a < 255`) codifica en PNG (`png.BestCompression`), si es opaca codifica en JPEG calidad 82.
    - `AssetHero`: recorte centrado `3.07:1` (`1032×336`, reduciendo si excede o manteniendo proporción), componiendo transparencia alfa sobre `brand_color` (o blanco `#FFFFFF`) antes de codificar en JPEG calidad 80.
- **`internal/infrastructure/storage` (Cliente S3 SigV4 puro en Go stdlib):**
  - Implementa AWS Signature Version 4 (`AWS4-HMAC-SHA256`) con `path-style` addressing (`<S3_ENDPOINT>/<S3_BUCKET>/<key>`), compatible con **Cloudflare R2**, **Neon Object Storage**, **AWS S3** y **GCS (S3-interop)**.
  - Seguridad estricta: `TLS >= 1.2`, timeout `10s`, **`CheckRedirect` retornando `http.ErrUseLastResponse`** (nunca reenvía cabeceras `Authorization`), payload firmado con `x-amz-content-sha256` completo (nunca `UNSIGNED-PAYLOAD`), `Cache-Control: public, max-age=31536000, immutable` en `PutObject` y `DeleteObject` idempotente (trata `404`/`204` como éxito).
  - Validación fail-fast en `config.LoadFromEnv`: `S3_BUCKET` DNS-safe (`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`), en `ENV=production` `S3_ENDPOINT` y `S3_PUBLIC_BASE_URL` exigen `https://` sin credenciales/query/fragment/`*`, y `S3_ENDPOINT` rechaza loopback/link-local/metadata (`localhost`, `127.0.0.0/8`, `::1`, `169.254.0.0/16`, `metadata.google.internal`).

### 3. Enriquecimiento de Google Wallet (`RF16`) y Portal Web (`RF11`)
- **`LoyaltyClass`:**
  - `programLogo`: `snapshot.LogoURL` (si existe) → fallback `GOOGLE_WALLET_LOGO_URL` → fallback oficial `gstatic.com` PNG.
  - `heroImage`: incluido si `snapshot.HeroImageURL != ""`.
- **`LoyaltyObject`:**
  - `secondaryLoyaltyPoints`: `{ "label": "Cupones", "balance": { "string": "<N> disponibles" } }` visible al frente de la tarjeta.
  - `linksModuleData.uris`:
    - Si `APP_BASE_URL` inicia con `https://`: enlace `"Ver mis cupones en Kupo"` apuntando a `<APP_BASE_URL>/app` (cero PII/tokens).
    - Si el negocio configuró coordenadas WGS 84: enlace `"Cómo llegar"` apuntando a `https://www.google.com/maps/search/?api=1&query=%.6f,%.6f`.
- **Portal Cliente Web (`RF11`):**
  - `readmodels.StampCardView` añade `LogoURL` y `BrandColor`; el frontend renderiza el logo en `<img referrerPolicy="no-referrer">` validando esquema `https://` (o `http://` solo en dev).

### 4. Seguridad HTTP en Upload Multipart (`RF20`)
- `POST /api/v1/admin/business/assets/{kind}` y `DELETE /api/v1/admin/business/assets/{kind}` protegidos por `adminOnly` + `assetRL` dedicado (**10 req/min** por IP).
- `csrfMiddleware` **sigue activo** (validando `Origin`, `Sec-Fetch-Site` y cookies), ampliando únicamente el check de `Content-Type` para aceptar `multipart/form-data` (vía `mime.ParseMediaType`) de forma exclusiva en `/api/v1/admin/business/assets/`.
- Lectura 100% en memoria con `http.MaxBytesReader(w, r.Body, 2<<20 + 64<<10)` + `r.MultipartReader()` leyendo la parte `"file"` acotada a `2 MiB` exactos (`io.LimitReader(part, 2<<20 + 1)` → `413 PAYLOAD_TOO_LARGE` si excede).

## Alternativas Consideradas
1. **AWS SDK v2 (`aws-sdk-go-v2/service/s3`) + `golang.org/x/image`:** Añade decenas de módulos a `go.mod` para apenas 2 operaciones (`PutObject`, `DeleteObject`) y un reescalado bilineal sencillo. La implementación en Go stdlib puro mantiene `go.mod` con 0 dependencias nuevas y 100% auditable.
2. **Almacenar imágenes en PostgreSQL (`BYTEA`):** Aumenta almacenamiento y egress de Neon Postgres (compartido con el Free Plan) y obliga a pasar cada vista por Cloud Run. Cloudflare R2 + `Cache-Control: immutable` reduce el costo a $0.

## Consecuencias
- **Positivas:** Costo operativo $0 en Cloudflare R2 (10 GB / 10M lecturas / $0 egress + caché de 1 año en navegador/CDN + caché de Google Wallet), 0 dependencias nuevas en `go.mod`, pases Google Wallet con marca completa, y degradación limpia cuando S3 no está configurado.
- **Trade-offs:** El procesamiento bilineal en Go puro corre en CPU del contenedor; el semáforo de 2 concurrencias y `assetRL` (10 req/min) protegen completamente la memoria y CPU de Cloud Run.
