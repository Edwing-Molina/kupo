# 0007. Integración Nativa de Apple Wallet (`.pkpass`, PassKit, APNs) y Google Wallet (API + *Skinny* JWT)

- **Estado:** Aceptado
- **Fecha:** 2026-12-28

## Contexto
Kupo v2.0 incorpora soporte nativo para **Apple Wallet** y **Google Wallet** (`RF14`–`RF19`, `RNF11`–`RNF12`) con las siguientes decisiones de producto y restricciones:
- **Un pase por negocio y cliente:** Tarjeta de sellos (`storeCard` en Apple / `LoyaltyClass` + `LoyaltyObject` en Google) con el **QR personal opaco (`qr_token`)** al frente, progreso de sellos (`active_stamps / stamps_goal`), ubicación principal del negocio para geofencing nativo y hasta **10 cupones elegibles vigentes** en el reverso/detalles del pase.
- **Sin dependencias externas frágiles ni CVEs (`RNF08`):** El ecosistema Go de librerías PKCS#7 suele estar archivado o introducir transitivas innecesarias.
- **Degradación limpia (`RNF11`):** El servidor debe arrancar normalmente sin credenciales de Apple o Google Wallet y exponer qué proveedores están activos en el portal del cliente.
- **Seguridad criptográfica estricta (`RNF12`):** Cero tokens en texto claro en PostgreSQL, cero PII/`qr_token` dentro de URLs de Google Wallet, y protección CSRF/anti-enumeración en todos los endpoints.

## Decisión

### 1. Frontera Clean Architecture del Módulo Wallet
- **`internal/domain/vo`:** Nuevos Value Objects puros:
  - `Coordinates` (`Latitude`, `Longitude` WGS 84 validando rango `[-90, 90]`, `[-180, 180]`, sin `NaN`/`Inf`).
  - `BrandColor` (`^#[0-9A-Fa-f]{6}$` normalizado a mayúsculas `#RRGGBB`, default `#0F766E`).
- **`internal/domain/business`:** Extensión de `Business` con `Location *Location` (`Coordinates *vo.Coordinates`, `Address string` ≤ 200 runes, `RelevantText string` ≤ 120 runes, sin caracteres de control ni BiDi overrides `U+202A–U+202E`/`U+2066–U+2069`) y `BrandColor vo.BrandColor`.
- **`internal/domain/wallet`:** Entidades y reglas puras (cero imports de `crypto/x509`, `net/http`, `jwt` ni SQL):
  - `Platform` (`APPLE` | `GOOGLE`), `Pass`, `AppleRegistration`, `PassSnapshot` (estado proyectado de sellos, recompensa, ubicación y hasta 10 cupones elegibles ordenados por `expires_at ASC`), `CouponSummary`, `NotificationType` (`COUPON_EXPIRING`), `NotificationStatus` (`PENDING` | `SENT` | `FAILED`).
  - Validadores puros de `DeviceLibraryID` (`^[A-Za-z0-9_-]{1,128}$`), `PushToken` (hex `32..256` chars), `MaxDevicesPerPass = 10`, `MaxBackFieldCoupons = 10` y `GoogleMaxPushPer24h = 3`.
- **`internal/application/wallet`:** Casos de uso y **puertos pequeños cohesivos** definidos en el consumidor (evitando interfaces monolíticas):
  - `Service`: emisión Apple (`IssueApplePass`), emisión Google (`IssueGooglePass`), operaciones PassKit (`RegisterAppleDevice`, `ListUpdatedApplePasses`, `GetLatestApplePass`, `UnregisterAppleDevice`), despacho de eventos (`NotifyCustomerPassChanged`, `NotifyBusinessPassesChanged`) y job de vencimiento (`ProcessExpiringCoupons`).
  - Puertos de persistencia (implementados por un único `*postgres.WalletRepo`): `PassStore` (`UpsertPass`, `GetBySerial`, `TouchPass`, `ListActivePassesByCustomer`, `ListActivePassesByBusiness`), `AppleRegistrationStore` (`RegisterAppleDevice`, `UnregisterAppleDevice`, `DeleteAppleDeviceByPushToken`, `ListApplePushTokens`, `ListUpdatedSerialsForDevice`), `GoogleQuotaStore` (`ReserveGooglePushQuota`), `ExpiryNotificationStore` (`ListExpiringCandidates`, `ClaimExpiryNotification`, `MarkExpiryNotificationStatus`) y `SnapshotReader`.
  - Puertos externos: `ApplePassPackager`, `AppleTokenDeriver`, `APNsClient`, `GoogleWalletClient`, `AsyncDispatcher`.
  - **Desacoplamiento de emisores de eventos:** Cada consumidor (`internal/application/loyalty`, `internal/application/coupon`, `internal/application/business`) declara su propia interfaz mínima opcional `WalletNotifier` (1–2 métodos), satisfecha implícitamente por `*wallet.Service` en `cmd/api/main.go` sin imports cruzados entre paquetes de `internal/application/**`.
- **`internal/infrastructure/wallet`:**
  - `apple/`: generación de `pass.json` tipado (`encoding/json.Marshal`), PNGs generados en memoria con `image/png`, `manifest.json` (SHA-1 como excepción oficial de formato Apple PassKit), **firma PKCS#7/CMS desacoplada en Go stdlib puro** (`encoding/asn1` + `crypto/rsa`/`crypto/ecdsa` + `crypto/sha256` + `crypto/x509` conforme a RFC 5652 `SignedData`), derivación HMAC-SHA256 de `authenticationToken` y cliente APNs HTTP/2 (`.p8` ES256 sobre `net/http` HTTP/2).
  - `google/`: cliente OAuth2 Service Account (JWT Bearer `RS256` usando `github.com/golang-jwt/jwt/v5` ya presente en `go.mod` + caché de access token con `sync.Mutex`), sincronización REST `walletobjects/v1` (`LoyaltyClass`, `LoyaltyObject` con estrategia upsert `PATCH` → fallback `POST` ante `404`, y `addMessage`), y firmador de **skinny Save JWT RS256**.

### 2. Estrategia Criptográfica de `authenticationToken` (Apple Wallet)
En lugar de almacenar un hash unidireccional SHA-256 (que impediría re-embeber el mismo token al re-descargar el pase) o el token en claro:
- Cada pase Apple almacena únicamente `serial_number` (UUID v4 aleatorio) y `auth_token_salt` (`crypto/rand`, 16 bytes) en PostgreSQL.
- Se configura la variable `WALLET_TOKEN_SECRET` (≥ 32 bytes, **separada** de `JWT_SECRET`).
- En memoria se deriva deterministamente:
  ```text
  token = Base64RawURL(HMAC-SHA256(WALLET_TOKEN_SECRET, "kupo:apple-pass:v1:" || serial_number || ":" || auth_token_salt))
  ```
- Produce 43 caracteres Base64URL (≥ 16 requeridos por Apple) y se valida siempre con `hmac.Equal` (tiempo constante).

### 3. Detalles Criptográficos, Payloads Apple & Google Wallet y Validación Fail-Fast
- **Firma CMS/PKCS#7 RFC 5652 (`.pkpass` `signature`):**
  - Firma desacoplada (`encapContentInfo` con `id-data` y `eContent` ausente), cadena de certificados `[signerCert, wwdrCert]` y digest SHA-256 sobre `manifest.json` (SHA-1 se usa exclusivamente para los digests internos de los archivos dentro de `manifest.json`).
  - **Ordenamiento DER `SET OF` obligatorio (RFC 5652 §5.4 / X.690 §11.6):** Los atributos firmados (`contentType`, `signingTime`, `messageDigest`) se serializan individualmente a DER, se ordenan lexicográficamente con `bytes.Compare`, se codifican bajo etiqueta **`SET` (`0x31`)** para calcular `SHA-256` y firmar, y se incrustan en `SignerInfo` bajo etiqueta **`[0] IMPLICIT` (`0xA0`)**.
  - **Soporte RSA y ECDSA + validación de par de llaves:** El firmador soporta `*rsa.PrivateKey` (`rsa.SignPKCS1v15`, OID `1.2.840.113549.1.1.11`) y `*ecdsa.PrivateKey` (`ecdsa.SignASN1`, OID `1.2.840.10045.4.3.2`) y valida en el constructor que `privateKey.Public()` coincide con `signerCert.PublicKey`.
- **Cliente APNs HTTP/2 (`.p8` ES256):**
  - Valida en el constructor que la llave `.p8` es `*ecdsa.PrivateKey` sobre curva `elliptic.P256()`.
  - Cachea el JWT provider ES256 (`kid=APPLE_APNS_KEY_ID`, `iss=APPLE_TEAM_ID`, `iat`) bajo `sync.Mutex` con renovación cada **45 minutos** (evitando `429 TooManyProviderTokenUpdates` y `403 ExpiredProviderToken`).
  - Envía `apns-topic: <APPLE_PASS_TYPE_ID>` y re-valida `^[0-9A-Fa-f]{32,256}$` en `pushToken` antes de construir `/3/device/{pushToken}`.
- **Apple `pass.json`:**
  - `formatVersion: 1`, `passTypeIdentifier`, `teamIdentifier`, `serialNumber`, `organizationName`, `description`, `backgroundColor`/`foregroundColor`/`labelColor` derivados de `brand_color`, `webServiceURL`, `authenticationToken`.
  - `barcodes`: `[{ "format": "PKBarcodeFormatQR", "message": "<qr_token>", "messageEncoding": "iso-8859-1" }]`.
  - `storeCard`: `primaryFields` (`active_stamps / stamps_goal`), `secondaryFields` (recompensa + contador de cupones activos con `changeMessage: "Ahora tienes %@"`), `auxiliaryFields` (último aviso con `changeMessage: "%@"` — plantilla constante del sistema sin interpolación de texto de usuario), `backFields` (dirección del local + hasta 10 cupones elegibles con código, beneficio y fecha UTC).
  - `locations`: si el negocio configuró coordenadas, `[{ "latitude": ..., "longitude": ..., "relevantText": ... }]`.
- **Google Wallet `LoyaltyClass` / `LoyaltyObject` y *Skinny* Save JWT:**
  - IDs aislados por entorno y tenant:
    - `class_id = <ISSUER_ID>.kupo_<env>_biz_<business_id>`
    - `object_id = <ISSUER_ID>.kupo_<env>_pass_<serial_number>`
  - Estrategia **upsert REST**: `PATCH /loyaltyClass/{id}` (o `/loyaltyObject/{id}`) con fallback automático a `POST /loyaltyClass` (o `/loyaltyObject`) si Google devuelve `404 Not Found`.
  - `LoyaltyClass` almacena `issuerName`, `programName`, `hexBackgroundColor`, `locations` (si existe) y `reviewStatus: UNDER_REVIEW`.
  - `LoyaltyObject` almacena `barcode` (`QR_CODE`, `qr_token`), `loyaltyPoints` (`active_stamps / stamps_goal`), `accountName` (nombre del cliente), `textModulesData` (recompensa + hasta 10 cupones elegibles).
  - **Skinny JWT (`RS256`):** contiene exclusivamente `iss`, `aud="google"`, `typ="savetowallet"`, `iat`, `origins` (desde `ALLOWED_ORIGINS`/`APP_BASE_URL`, prohibido vacío o `*` en producción) y `payload.loyaltyObjects: [{ "id": "<object_id>" }]`. Cero `qr_token` ni PII en la URL.
- **Validaciones Fail-Fast en `config.LoadFromEnv` y Anti-SSRF:**
  - Claves privadas PEM/JSON parseadas 100% en memoria (cero archivos temporales); hosts externos fijos con TLS ≥ 1.2 (`api.push.apple.com`, `api.sandbox.push.apple.com`, `walletobjects.googleapis.com`, `oauth2.googleapis.com`), sobreescribibles solo vía constructor en tests `httptest`.
  - Si `WALLET_TOKEN_SECRET` está presente: exigir `len >= 32` y desigualdad en tiempo constante frente a `JWT_SECRET` (comparando `sha256.Sum256`).
  - En `ENV=production`: exigir `https://` en `PUBLIC_API_URL` (si Apple Wallet activo) y `origins` no vacío, exclusivamente `https://` y sin `*` (si Google Wallet activo).

### 4. Superficie HTTP, CSRF y Cabeceras
- **Emisión cliente (protegidas por sesión + CSRF + `RateLimiter`):**
  - `POST /api/v1/customer/wallet/apple/{business_id}` → `200 OK` (`application/vnd.apple.pkpass`). El frontend en React realiza `fetch(..., { method: "POST", credentials: "include" })` y dispara la descarga/apertura del `Blob` (`application/vnd.apple.pkpass`).
  - `POST /api/v1/customer/wallet/google/{business_id}` → `200 OK` (`{ "save_url": "https://pay.google.com/gp/v/save/..." }`).
- **PassKit Web Service (`/api/v1/wallet/apple/v1/...`):**
  - Exento de `csrfMiddleware` por prefijo exacto, sin lectura de cookies y con **`passKitRL` dedicado** (separado de `opRL`) + `logRL` (10 req/min) en `/log`.
  - En `GET .../passes/{passTypeID}/{serial}` se establece `w.Header().Set("Cache-Control", "private, no-cache")` y `w.Header().Del("Pragma")` junto con `Last-Modified` para compatibilidad completa con revalidación condicional `If-Modified-Since` / `304 Not Modified` de iOS.

## Alternativas Consideradas
1. **Librería externa PKCS#7 (`go.mozilla.org/pkcs7` o `github.com/fullsailor/pkcs7`):** Archivadas/sin mantenimiento activo y con riesgo de CVEs en `govulncheck`. La implementación RFC 5652 `SignedData` en Go stdlib (~180 líneas bien testeadas) elimina dependencias externas.
2. **Librería oficial `google.golang.org/api/walletobjects`:** Añade decenas de dependencias transitivas para apenas 4 llamadas REST JSON (`PUT/PATCH/POST`). Un cliente `net/http` tipado con OAuth2 JWT Bearer usando `golang-jwt/jwt/v5` (ya presente) mantiene `go.mod` limpio y auditable.
3. **Guardar `authenticationToken` cifrado AES-256-GCM:** Válido, pero la derivación determinista `HMAC-SHA256(secret, serial, salt)` es más simple, libre de gestión de nonces y ofrece las mismas garantías de confidencialidad en reposo.

## Consecuencias
- **Positivas:** **Cero nuevas dependencias externas en `go.mod`**, 100% verificable en CI con certificados efímeros (`crypto/rsa`, `crypto/ecdsa`, `crypto/x509`) y `httptest.Server`, separación limpia de capas y degradación segura cuando faltan credenciales.
- **Trade-offs:** La implementación propia de CMS/PKCS#7 RFC 5652 requiere pruebas unitarias exhaustivas validando la estructura ASN.1 DER, cadena de certificados y verificación criptográfica de la firma (e idealmente validación cruzada con `openssl` en local cuando esté disponible).
