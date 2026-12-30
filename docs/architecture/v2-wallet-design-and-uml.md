# Diseño de Arquitectura, Diagramas de Flujo y UML — Kupo v2.0 (Apple Wallet, Google Wallet y Recuperación de Contraseña)

Documento de diseño técnico derivado del [ERS IEEE 830 v2.0](../specs/ERS-IEEE830-Kupo.md) y los ADRs [0006](../adr/0006-recuperacion-contrasena-smtp-y-seguridad.md), [0007](../adr/0007-apple-google-wallet-pases-y-criptografia.md) y [0008](../adr/0008-wallet-persistencia-concurrencia-y-despacho-cloud-run.md).

---

## 1. Arquitectura de Componentes y Fronteras Clean Architecture (UML)

Todas las dependencias apuntan estrictamente hacia el centro (`infrastructure → application → domain`). Ningún paquete de `internal/domain/**` importa librerías criptográficas de certificados, HTTP, SQL ni paquetes externos.

```mermaid
flowchart TB
    subgraph Clients["Clientes y Sistemas Externos"]
        Web["Frontend React + TS\n(Portal Cliente, Recepción, Admin)"]
        IOS["Apple Wallet (iOS)\nPassKit Client"]
        Android["Google Wallet (Android)"]
        Scheduler["Cloud Scheduler / Cron"]
    end

    subgraph InfraIn["internal/infrastructure/http (Adaptadores Primarios)"]
        MW["securityHeaders -> cors -> csrf(exento prefijo exacto) -> RateLimiter(TRUST_PROXY)"]
        CustH["Wallet Customer Handlers\n(POST apple/google)"]
        AdminH["Business Profile Handler\n(GET/PUT location & brand_color)"]
        PassKitH["Apple PassKit Handlers\n(5 endpoints v1, ApplePass auth)"]
        JobH["Internal Job Handler\n(X-Internal-Job-Secret)"]
        AuthH["Auth / PasswordReset Handlers"]
    end

    subgraph App["internal/application (Casos de Uso y Puertos)"]
        WalletSvc["wallet.Service\n(Issue, PassKit, Notify, ExpiringJob)"]
        BizSvc["auth.Service / business.ProfileService"]
        LoyaltySvc["loyalty.Service"]
        CouponSvc["coupon.Service"]
        ResetSvc["auth.PasswordResetService"]
    end

    subgraph Domain["internal/domain (Núcleo Puro - Cero Deps Externas)"]
        VO["vo: Coordinates, BrandColor, Money, Currency, Phone"]
        BizDom["business: Business, Location"]
        WalletDom["wallet: Pass, AppleRegistration, PassSnapshot, CouponSummary, Quota/Limits"]
        CoreDom["loyalty, coupon, customer, auth"]
    end

    subgraph InfraOut["internal/infrastructure (Adaptadores Secundarios)"]
        PG["postgres: WalletRepo, BusinessRepo, PasswordResetRepo (pgx/v5)"]
        AppleInfra["wallet/apple: PKPassPackager (RFC5652 stdlib), HMACDeriver, APNsClient HTTP/2"]
        GoogleInfra["wallet/google: OAuth2Client, WalletAPIClient, SkinnyJWTSigner"]
        Disp["wallet/dispatcher: BoundedDispatcher (5 workers, queue 256)"]
        SMTP["email: SMTPSender (DialContext 5s) / LogSender (solo dev)"]
    end

    subgraph External["Servicios Externos y Persistencia"]
        DB[("PostgreSQL 16 (Neon)")]
        APNs["Apple APNs HTTP/2"]
        GWAPI["Google Wallet API v1"]
        SMTPServer["SMTP Server"]
    end

    Web --> MW
    IOS --> MW
    Scheduler --> MW
    MW --> CustH & AdminH & PassKitH & JobH & AuthH

    CustH & PassKitH & JobH --> WalletSvc
    AdminH --> BizSvc
    AuthH --> ResetSvc
    LoyaltySvc -.via puerto WalletNotifier.-> WalletSvc
    CouponSvc -.via puerto WalletNotifier.-> WalletSvc
    BizSvc -.via puerto WalletNotifier.-> WalletSvc

    WalletSvc --> WalletDom & BizDom & VO
    BizSvc --> BizDom & VO
    ResetSvc --> CoreDom

    PG -.implementa puertos.-> WalletSvc & BizSvc & ResetSvc
    AppleInfra -.implementa puertos.-> WalletSvc
    GoogleInfra -.implementa puertos.-> WalletSvc
    Disp -.implementa AsyncDispatcher.-> WalletSvc
    SMTP -.implementa EmailSender.-> ResetSvc

    PG --> DB
    AppleInfra --> APNs
    GoogleInfra --> GWAPI
    SMTP --> SMTPServer
    Android <--> GWAPI
```

---

## 2. Diagrama Entidad-Relación (ER) — Modelo de Datos v2.0

```mermaid
erDiagram
    businesses {
        uuid id PK
        text name
        char_3 currency
        text timezone
        double_precision latitude "nullable, [-90..90]"
        double_precision longitude "nullable, [-180..180]"
        text address "nullable, <=200 runes"
        text relevant_text "nullable, <=120 runes"
        char_7 brand_color "nullable, #RRGGBB"
        timestamptz created_at
    }

    customers {
        uuid id PK
        text name
        text phone UK
        text email UK
        text password_hash
        uuid qr_token UK
        timestamptz created_at
    }

    business_customers {
        uuid business_id PK,FK
        uuid customer_id PK,FK
        timestamptz created_at
    }

    loyalty_programs {
        uuid business_id PK,FK
        int stamps_goal
        text reward_type
        bigint reward_value
        char_3 reward_currency
        text reward_title
        int reward_valid_days
        timestamptz updated_at
    }

    coupons {
        uuid id PK
        uuid business_id FK
        uuid customer_id FK "nullable"
        text code
        boolean is_public
        text discount_type
        bigint discount_value
        int max_uses
        int used_count
        timestamptz starts_at
        timestamptz expires_at
        text status
    }

    wallet_passes {
        uuid id PK
        uuid business_id FK
        uuid customer_id FK
        text platform "APPLE | GOOGLE"
        uuid serial_number UK
        bytea auth_token_salt ">=16 bytes"
        text google_object_id UK "nullable"
        text last_event_message
        timestamptz updated_at
        timestamptz created_at
    }

    apple_pass_registrations {
        uuid wallet_pass_id PK,FK
        text device_library_id PK
        text push_token
        timestamptz created_at
        timestamptz updated_at
    }

    wallet_push_quota_logs {
        uuid id PK
        uuid wallet_pass_id FK
        text reason
        timestamptz created_at
    }

    wallet_notifications {
        uuid id PK
        uuid wallet_pass_id FK
        uuid coupon_id FK
        text notification_type "COUPON_EXPIRING"
        text status "PENDING | SENT | FAILED"
        timestamptz created_at
        timestamptz sent_at "nullable"
    }

    password_reset_tokens {
        uuid id PK
        uuid user_id
        text user_type "STAFF | CUSTOMER"
        text token_hash UK
        timestamptz expires_at
        timestamptz used_at "nullable"
        timestamptz created_at
    }

    businesses ||--o{ business_customers : "inscribe"
    customers ||--o{ business_customers : "participa"
    businesses ||--o| loyalty_programs : "configura"
    businesses ||--o{ coupons : "emite"
    businesses ||--o{ wallet_passes : "posee"
    customers ||--o{ wallet_passes : "guarda"
    wallet_passes ||--o{ apple_pass_registrations : "registra (max 10)"
    wallet_passes ||--o{ wallet_push_quota_logs : "contabiliza (max 3/24h)"
    wallet_passes ||--o{ wallet_notifications : "notifica"
    coupons ||--o{ wallet_notifications : "origina alerta"
```

---

## 3. Diagrama de Clases UML — Dominio, Aplicación e Infraestructura Wallet

```mermaid
classDiagram
    direction LR

    class Coordinates {
        +float64 Latitude
        +float64 Longitude
        +NewCoordinates(lat, lng float64) (Coordinates, error)
    }

    class BrandColor {
        +string Hex
        +DefaultBrandColor() BrandColor
        +NewBrandColor(raw string) (BrandColor, error)
    }

    class Location {
        +*Coordinates Coordinates
        +string Address
        +string RelevantText
        +NewLocation(coords, address, relevantText) (*Location, error)
        +EffectiveRelevantText(businessName string) string
    }

    class Business {
        +string ID
        +string Name
        +vo.Currency Currency
        +string Timezone
        +*Location Location
        +vo.BrandColor BrandColor
        +UpdateProfile(loc *Location, color vo.BrandColor)
    }

    class Pass {
        +string ID
        +string BusinessID
        +string CustomerID
        +Platform Platform
        +string SerialNumber
        +[]byte AuthTokenSalt
        +string GoogleObjectID
        +string LastEventMessage
        +time.Time UpdatedAt
        +time.Time CreatedAt
    }

    class PassSnapshot {
        +string BusinessID
        +string BusinessName
        +vo.BrandColor BrandColor
        +*Location Location
        +string CustomerID
        +string CustomerName
        +string CustomerQRToken
        +int ActiveStamps
        +int StampsGoal
        +string RewardSummary
        +[]CouponSummary ActiveCoupons
        +string LastEventMessage
        +time.Time UpdatedAt
    }

    class WalletService {
        -PassStore passes
        -AppleRegistrationStore appleRegs
        -GoogleQuotaStore googleQuota
        -ExpiryNotificationStore expiryNotifs
        -SnapshotReader snapshots
        -ApplePassPackager applePackager
        -AppleTokenDeriver tokenDeriver
        -APNsClient apns
        -GoogleWalletClient google
        -AsyncDispatcher dispatcher
        +ProviderStatus() ProviderStatus
        +IssueApplePass(ctx, customerID, businessID) ([]byte, string, error)
        +IssueGooglePass(ctx, customerID, businessID) (string, error)
        +RegisterAppleDevice(ctx, passTypeID, serial, deviceID, pushToken, authToken) (bool, error)
        +ListUpdatedApplePasses(ctx, deviceID, passTypeID, since) ([]string, time.Time, error)
        +GetLatestApplePass(ctx, passTypeID, serial, authToken, ifModifiedSince) ([]byte, time.Time, bool, error)
        +UnregisterAppleDevice(ctx, passTypeID, serial, deviceID, authToken) error
        +NotifyCustomerPassChanged(businessID, customerID, message, notifyPush)
        +NotifyBusinessPassesChanged(businessID, updateClassOnly)
        +ProcessExpiringCoupons(ctx, batchSize) (ExpiringJobReport, error)
    }

    class PassStore {
        <<interface>>
        +UpsertPass(ctx, pass) (*Pass, error)
        +GetBySerial(ctx, serial) (*Pass, error)
        +TouchPass(ctx, passID, eventMsg, now) error
        +ListActivePassesByCustomer(ctx, businessID, customerID) ([]Pass, error)
        +ListActivePassesByBusiness(ctx, businessID, limit) ([]Pass, error)
    }

    class AppleRegistrationStore {
        <<interface>>
        +RegisterAppleDevice(ctx, passID, deviceID, pushToken, maxDevices, now) (bool, error)
        +UnregisterAppleDevice(ctx, passID, deviceID) error
        +DeleteAppleDeviceByPushToken(ctx, passID, pushToken) error
        +ListApplePushTokens(ctx, passID) ([]string, error)
        +ListUpdatedSerialsForDevice(ctx, deviceID, since) ([]string, time.Time, error)
    }

    class GoogleQuotaStore {
        <<interface>>
        +ReserveGooglePushQuota(ctx, passID, reason, maxPer24h, now) (bool, error)
    }

    class ExpiryNotificationStore {
        <<interface>>
        +ListExpiringCandidates(ctx, now, window, batchSize) ([]ExpiringCandidate, error)
        +ClaimExpiryNotification(ctx, passID, couponID, isGoogle, maxPer24h, now) (ClaimResult, error)
        +MarkExpiryNotificationStatus(ctx, notifID, status, now) error
    }

    class WalletNotifier {
        <<interface en consumidor>>
        +NotifyCustomerPassChanged(businessID, customerID, message, notifyPush)
        +NotifyBusinessPassesChanged(businessID, updateClassOnly)
    }

    class ApplePassPackager {
        <<interface>>
        +PassTypeID() string
        +BuildPKPass(snapshot, serial, authToken) ([]byte, error)
    }

    class GoogleWalletClient {
        <<interface>>
        +SyncLoyaltyClass(ctx, classID, snapshot) error
        +SyncLoyaltyObject(ctx, classID, objectID, snapshot) error
        +AddMessage(ctx, objectID, header, body) error
        +SignSaveURL(objectID string) (string, error)
    }

    class APNsClient {
        <<interface>>
        +SendPassUpdate(ctx, pushToken string) error
    }

    Business "1" *-- "0..1" Location
    Location "1" *-- "0..1" Coordinates
    Business "1" *-- "1" BrandColor
    WalletService ..|> WalletNotifier
    WalletService --> PassStore
    WalletService --> AppleRegistrationStore
    WalletService --> GoogleQuotaStore
    WalletService --> ExpiryNotificationStore
    WalletService --> ApplePassPackager
    WalletService --> GoogleWalletClient
    WalletService --> APNsClient
    WalletService ..> Pass
    WalletService ..> PassSnapshot
```

---

## 4. Diagramas de Estados UML (`stateDiagram-v2`)

### 4.1 Ciclo de Vida del Pase Wallet (`WalletPass`)

```mermaid
stateDiagram-v2
    [*] --> NoEmitido
    NoEmitido --> EmitidoApple : POST /customer/wallet/apple/{biz}\n(crea serial UUID v4 + salt)
    NoEmitido --> EmitidoGoogle : POST /customer/wallet/google/{biz}\n(crea LoyaltyClass + LoyaltyObject + Skinny JWT)

    EmitidoApple --> ActivoApple : POST PassKit /registrations\n(>=1 pushToken, max 10)
    ActivoApple --> ActivoApple : Evento RF18 / Alerta RF19\n(touch updated_at + APNs push)
    ActivoApple --> EmitidoApple : DELETE /registrations o APNs 410\n(0 dispositivos registrados)

    EmitidoGoogle --> SincronizadoGoogle : Evento RF18 silencioso\n(PATCH LoyaltyClass / LoyaltyObject)
    SincronizadoGoogle --> NotificadoGoogle : Evento RF06 o RF19\n(reserva cuota <3/24h + addMessage)
    SincronizadoGoogle --> CuotaAgotada24h : Cuota 3/24h alcanzada o HTTP 429\n(solo PATCH silencioso)
    CuotaAgotada24h --> SincronizadoGoogle : Ventana 24h liberada
    NotificadoGoogle --> SincronizadoGoogle : Siguiente actualización
```

### 4.2 Ciclo de Vida de Alerta de Cupón por Vencer (`RF19`)

```mermaid
stateDiagram-v2
    [*] --> CandidatoElegible : Cupón ACTIVE, starts_at<=now,\nnow<expires_at<=now+window,\nno redimido, pase activo
    CandidatoElegible --> ClaimTX : TX FOR UPDATE wallet_passes
    ClaimTX --> OmitidoDuplicado : ON CONFLICT (pass, coupon, type)\n(0 consumo de cuota)
    ClaimTX --> OmitidoCuota : Google cuota 3/24h llena\n(ROLLBACK; reevaluable luego)
    ClaimTX --> PENDING : COMMIT notificación PENDING\n(+ cuota Google si aplica)
    PENDING --> SENT : Push APNs / Google OK\n(sent_at = now)
    PENDING --> FAILED : Error o timeout <=4s\n(at-most-once, sin bucle)
    OmitidoCuota --> [*]
    OmitidoDuplicado --> [*]
    SENT --> [*]
    FAILED --> [*]
```

---

## 5. Diagramas de Flujo y Secuencia

### 5.1 Flujo de Emisión Apple Wallet (`.pkpass`) y Protocolo PassKit (`RF15`, `RF17`)

```mermaid
sequenceDiagram
    actor C as Cliente (Navegador / iOS)
    participant API as Backend Go (wallet.Service)
    participant PG as PostgreSQL
    participant Apple as Apple Wallet (PassKit Client)

    C->>API: POST /api/v1/customer/wallet/apple/{business_id} (Cookie + CSRF)
    API->>PG: Verificar business_customers + loyalty_programs
    alt No inscrito o negocio inexistente
        API-->>C: 404 NOT_FOUND (uniforme)
    else Sin programa de sellos
        API-->>C: 404 LOYALTY_PROGRAM_NOT_CONFIGURED
    else Elegible
        API->>PG: Upsert wallet_passes (APPLE, serial UUID v4, salt 16B)
        API->>PG: Leer PassSnapshot (sellos vigentes, ubicación, <=10 cupones elegibles)
        API->>API: Derivar authToken = HMAC-SHA256(WALLET_TOKEN_SECRET, serial, salt)
        API->>API: Construir pass.json + PNGs + manifest.json (SHA-1) + signature (PKCS#7 RFC5652)
        API-->>C: 200 OK (application/vnd.apple.pkpass)
    end

    C->>Apple: Abre .pkpass y pulsa "Agregar"
    Apple->>API: POST /api/v1/wallet/apple/v1/devices/{devID}/registrations/{passTypeID}/{serial}\nAuthorization: ApplePass <authToken>
    API->>API: Validar passTypeID + hmac.Equal(authToken)
    API->>PG: TX FOR UPDATE wallet_passes -> validar <=10 dispositivos -> Upsert apple_pass_registrations
    API-->>Apple: 201 Created (nuevo) / 200 OK (existente) / 409 (límite 10)
```

### 5.2 Flujo de Emisión Google Wallet con *Skinny* Save JWT (`RF16`)

```mermaid
sequenceDiagram
    actor C as Cliente (Web / Android)
    participant API as Backend Go (wallet.Service)
    participant PG as PostgreSQL
    participant GW as Google Wallet API (walletobjects/v1)

    C->>API: POST /api/v1/customer/wallet/google/{business_id} (Cookie + CSRF)
    API->>PG: Verificar business_customers + loyalty_programs
    API->>PG: Upsert wallet_passes (GOOGLE, serial UUID v4, object_id)
    API->>PG: Leer PassSnapshot (qr_token, sellos, ubicación, <=10 cupones)
    API->>GW: PUT/POST LoyaltyClass (timeout <=5s, OAuth2 Bearer)
    API->>GW: PUT/POST LoyaltyObject (QR_CODE + sellos + textModulesData)
    API->>API: Firmar Skinny JWT RS256 ({ id: object_id }, origins=ALLOWED_ORIGINS)
    API-->>C: 200 OK { save_url: "https://pay.google.com/gp/v/save/<jwt>" }
    C->>GW: Abre save_url en un toque y guarda tarjeta en Google Wallet
```

### 5.3 Flujo de Actualización Push Automática ante Sello / Recompensa (`RF06` + `RF18`)

```mermaid
flowchart TD
    A["RF06: GrantStamp COMMIT en PostgreSQL\n(200 OK inmediato a Recepción)"] --> B["Encolar evento en BoundedDispatcher\n(cola max 256, 5 workers)"]
    B -->|Cola llena| C["Log warning backpressure\n(sin bloquear ni OOM)"]
    B -->|Worker toma tarea\ntimeout <=5s| D["Leer pases activos del cliente en business_id"]
    D --> E{"Plataforma"}
    E -->|APPLE con >=1 registro| F["Touch updated_at + last_event_message en PG"]
    F --> G["Enviar push vacío APNs HTTP/2 a cada pushToken"]
    G -->|APNs 410 Unregistered| H["DELETE registro obsoleto en apple_pass_registrations"]
    G -->|APNs 200 OK| I["iOS invoca GET /registrations y GET /passes\nMuestra push nativo vía changeMessage"]
    E -->|GOOGLE| J["PATCH LoyaltyObject (sellos y cupones actualizados)"]
    J --> K{"¿Evento de alto valor\n(sello o recompensa)?"}
    K -->|No| L["Fin actualización silenciosa"]
    K -->|Sí| M["TX FOR UPDATE wallet_passes:\n¿wallet_push_quota_logs 24h < 3?"]
    M -->|No| L
    M -->|Sí| N["Insertar log cuota + POST addMessage (TEXT_AND_NOTIFY)"]
```

### 5.4 Flujo del Job Interno de Alertas de Cupones por Vencer (`RF19`)

```mermaid
flowchart TD
    A["Cloud Scheduler / Cron\nPOST /api/v1/internal/jobs/expiring-coupons"] --> B{"¿Tiene Origin o\nSec-Fetch-Site?"}
    B -->|Sí| C["403 Forbidden"]
    B -->|No| D{"¿INTERNAL_JOB_SECRET\nconfigurado?"}
    D -->|No| E["503 Service Unavailable"]
    D -->|Sí| F{"ConstantTimeCompare\nSHA256(header) == SHA256(secret)"}
    F -->|No| G["401 Unauthorized"]
    F -->|Sí| H["Consultar hasta batch_size (100..500)\ncandidatos elegibles en (now, now+window]"]
    H --> I["Worker pool (5 workers, presupuesto global 10s)"]
    I --> J["TX ACID ClaimExpiryNotification (FOR UPDATE wallet_passes):\n1. INSERT wallet_notifications PENDING ON CONFLICT DO NOTHING\n2. Si Google: validar cuota 3/24h (ROLLBACK si llena) e insertar cuota"]
    J -->|ON CONFLICT| N["skipped_duplicate++ (0 consumo de cuota)"]
    J -->|Cuota llena ROLLBACK| L["skipped_quota++ (reevaluable luego)"]
    J -->|COMMIT PENDING| O["Actualizar pase + enviar push APNs / addMessage (timeout <=4s)"]
    O -->|Éxito| P["UPDATE status='SENT', sent_at=now; notified++"]
    O -->|Error| Q["UPDATE status='FAILED'; failed++"]
    P & Q & L & N --> R["200 OK { evaluated, notified, skipped_duplicate, skipped_quota, failed }"]
```

---

## 6. Contratos de Endpoints HTTP v2.0 y Variables de Entorno

### 6.1 Nuevos Endpoints HTTP v2.0

| Método y Ruta | Rol / Auth | Middlewares | Respuestas Clave |
| :--- | :--- | :--- | :--- |
| `GET /api/v1/admin/business/profile` | `ADMIN` (cookie JWT + staff activo) | `authMW`, `activeStaffMW`, `adminOnly` | `200`, `401`, `403`, `404` |
| `PUT /api/v1/admin/business/profile` | `ADMIN` (cookie JWT + staff activo) | `csrf`, `opRL`, `adminOnly` | `200`, `400`, `401`, `403`, `422` |
| `POST /api/v1/customer/wallet/apple/{business_id}` | `CUSTOMER` (cookie JWT) | `csrf`, `opRL`, `customerOnly` | `200` (`.pkpass`), `401`, `404`, `503` |
| `POST /api/v1/customer/wallet/google/{business_id}` | `CUSTOMER` (cookie JWT) | `csrf`, `opRL`, `customerOnly` | `200` (`save_url`), `401`, `404`, `503` |
| `POST /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}/{serial}` | `ApplePass <token>` | Exento CSRF, `passKitRL` | `201`, `200`, `400`, `401`, `409` |
| `GET /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}` | Público PassKit | Exento CSRF, `passKitRL` | `200`, `204`, `400` |
| `GET /api/v1/wallet/apple/v1/passes/{passTypeID}/{serial}` | `ApplePass <token>` | Exento CSRF, `passKitRL` | `200` (`.pkpass`), `304`, `401` |
| `DELETE /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}/{serial}` | `ApplePass <token>` | Exento CSRF, `passKitRL` | `200`, `401` |
| `POST /api/v1/wallet/apple/v1/log` | Público PassKit | Exento CSRF, `logRL` (10/min), `MaxBytes` 16 KiB | `200`, `400`, `413` |
| `POST /api/v1/internal/jobs/expiring-coupons` | `X-Internal-Job-Secret` | Exento CSRF (rechaza `Origin`/`Sec-Fetch-Site`), `jobRL` (10/min), `MaxBytes` 4 KiB | `200`, `401`, `403`, `503` |

> También se actualiza `GET /api/v1/customer/portal` (`RF11`) para incluir las banderas de nivel superior `apple_wallet_enabled` y `google_wallet_enabled` conforme al ERS v2.0.

### 6.2 Nuevas Variables de Entorno (`internal/infrastructure/config`)

| Variable | Obligatoria | Default / Regla | Propósito |
| :--- | :--- | :--- | :--- |
| `TRUST_PROXY` | No | `false` | Habilita extracción segura de IP cliente desde `X-Forwarded-For` (`netip.ParseAddr` + `Unmap`). |
| `TRUSTED_PROXY_HOPS` | No | `1` (`>= 1`) | Número de proxies confiables desde la derecha (1 = Cloud Run GFE; 2 = Cloudflare + Cloud Run). |
| `PUBLIC_API_URL` | Si Apple Wallet activo | `""` | URL pública HTTPS base para `webServiceURL` de Apple PassKit (`<PUBLIC_API_URL>/api/v1/wallet/apple`). |
| `WALLET_TOKEN_SECRET` | Si Apple Wallet activo | `""` (≥ 32 bytes, ≠ `JWT_SECRET`) | Clave maestra HMAC-SHA256 para derivar `authenticationToken` de pases Apple. |
| `APPLE_PASS_TYPE_ID` | Si Apple Wallet activo | `""` | Identificador `pass.com.kupo...`. |
| `APPLE_TEAM_ID` | Si Apple Wallet activo | `""` | Apple Developer Team ID (10 chars). |
| `APPLE_PASS_CERT_PEM` | Si Apple Wallet activo | `""` (PEM en env/Secret Manager) | Certificado X.509 Pass Type ID (en memoria). |
| `APPLE_PASS_KEY_PEM` | Si Apple Wallet activo | `""` (PEM en env/Secret Manager) | Llave privada RSA/ECDSA del Pass Type ID (en memoria). |
| `APPLE_WWDR_CERT_PEM` | Si Apple Wallet activo | `""` (PEM en env/Secret Manager) | Certificado intermedio Apple WWDR G4 (en memoria). |
| `APPLE_APNS_KEY_ID` | Opcional (push APNs) | `""` | Key ID de clave `.p8` APNs. |
| `APPLE_APNS_KEY_PEM` | Opcional (push APNs) | `""` (PEM ES256) | Llave privada `.p8` APNs para push HTTP/2. |
| `APPLE_APNS_SANDBOX` | No | `false` | Usa `api.sandbox.push.apple.com` en pruebas. |
| `GOOGLE_WALLET_ISSUER_ID` | Si Google Wallet activo | `""` | Issuer ID de Google Pay & Wallet Console. |
| `GOOGLE_WALLET_SA_JSON` | Si Google Wallet activo | `""` (JSON en env/Secret Manager) | Credenciales Service Account (parseadas en memoria). |
| `WALLET_EXPIRY_ALERT_WINDOW` | No | `24h` (rango `1h..168h`) | Ventana previa al vencimiento para `RF19`. |
| `INTERNAL_JOB_SECRET` | Para `RF19` | `""` (≥ 32 bytes en `ENV=production`) | Secreto compartido para `POST /api/v1/internal/jobs/expiring-coupons`. |

---

## 7. Extensión `v2.1` — Personalización Visual de Pases y Object Storage S3/R2 ([ADR 0009](../adr/0009-personalizacion-wallet-y-storage-s3-r2.md))

### 7.1 Diagrama de Clases UML — Procesamiento de Medios y Storage S3 SigV4

```mermaid
classDiagram
    direction LR

    class ProfileService {
        -Repository repo
        -AssetStorage storage
        -ImageProcessor processor
        -WalletNotifier notifier
        +StorageEnabled() bool
        +GetProfile(ctx, businessID) (*Business, error)
        +UpdateProfile(ctx, in) (*Business, error)
        +UploadAsset(ctx, businessID, kind, rawBytes) (*Business, error)
        +DeleteAsset(ctx, businessID, kind) (*Business, error)
    }

    class AssetStorage {
        <<interface>>
        +PutObject(ctx, key, contentType, cacheControl, data) (string, error)
        +DeleteObject(ctx, key) error
    }

    class ImageProcessor {
        <<interface>>
        +Process(ctx, kind, rawBytes, bgHex) (ProcessedImage, error)
    }

    class MediaProcessor {
        -chan sem "cap=2 anti-OOM"
        +Process(ctx, kind, rawBytes, bgHex) (ProcessedImage, error)
    }

    class S3SigV4Client {
        -string endpoint
        -string region
        -string bucket
        -string publicBaseURL
        -http.Client client "CheckRedirect disabled, TLS>=1.2"
        +PutObject(ctx, key, contentType, cacheControl, data) (string, error)
        +DeleteObject(ctx, key) error
    }

    ProfileService --> AssetStorage
    ProfileService --> ImageProcessor
    MediaProcessor ..|> ImageProcessor
    S3SigV4Client ..|> AssetStorage
```

### 7.2 Flujo Seguro de Carga, Optimización y Reemplazo en Cloudflare R2 (`RF20`)

```mermaid
flowchart TD
    A["POST /api/v1/admin/business/assets/{kind}\n(Cookie ADMIN + CSRF Origin/Sec-Fetch-Site + assetRL 10/min)"] --> B["MultipartReader 100% en memoria\n(MaxBytes 2MiB+64KiB, parte file <= 2MiB)"]
    B -->|Excede 2 MiB| C["413 PAYLOAD_TOO_LARGE"]
    B -->|OK| D["Adquirir semáforo imagen (max 2)\nimage.DecodeConfig: PNG/JPEG, <=4096x4096, <=16MP"]
    D -->|SVG / inválido / bomb| E["422 INVALID_IMAGE"]
    D -->|OK| F["Decode píxeles (0 EXIF) + Recorte/Bilineal:\nlogo <=660x660 (PNG alfa o JPEG q82)\nhero 1032x336 (alfa sobre brand_color -> JPEG q80)"]
    F --> G["Clave inmutable:\nbusinesses/{biz}/{kind}-{sha256_12}.{ext}"]
    G --> H{"¿newKey == oldKey?"}
    H -->|Sí - Deduplicado| I["Omitir PutObject y DeleteObject"]
    H -->|No| J["S3 SigV4 PutObject\nCache-Control: public, max-age=31536000, immutable"]
    J --> K["UPDATE businesses SET url, key en PostgreSQL"]
    K --> L["DeleteObject best-effort sobre oldKey\n(si prefijo businesses/{biz}/)"]
    L & I --> M["NotifyBusinessPassesChanged(biz, true)\n-> PATCH Google LoyaltyClass (programLogo + heroImage)"]
    M --> N["200 OK (perfil actualizado)"]
```

### 7.3 Nuevos Endpoints y Variables de Entorno `v2.1`

| Método y Ruta | Auth / Middlewares | Respuestas |
| :--- | :--- | :--- |
| `POST /api/v1/admin/business/assets/{kind}` | `ADMIN`, `csrfMiddleware` (multipart permitido solo aquí), `assetRL` (10/min) | `200`, `400`, `401`, `403`, `413`, `422`, `503` |
| `DELETE /api/v1/admin/business/assets/{kind}` | `ADMIN`, `csrfMiddleware`, `assetRL` (10/min) | `200`, `401`, `403`, `422` |

| Variable | Default / Regla | Propósito |
| :--- | :--- | :--- |
| `S3_ENDPOINT` | `""` (`https://` sin loopback/metadata en prod) | Endpoint S3 (ej. `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`). |
| `S3_REGION` | `"auto"` | Región S3 SigV4 (`auto` para Cloudflare R2). |
| `S3_BUCKET` | `""` (DNS-safe) | Nombre del bucket (ej. `kupo-media`). |
| `S3_ACCESS_KEY_ID` | `""` | Access Key ID del token S3/R2. |
| `S3_SECRET_ACCESS_KEY` | `""` | Secret Access Key del token S3/R2. |
| `S3_PUBLIC_BASE_URL` | `""` (`https://` en prod) | URL pública base del bucket/CDN (ej. `https://pub-xxx.r2.dev` o `https://media.kupo.mx`). |
| `GOOGLE_WALLET_LOGO_URL` | `""` (fallback gstatic PNG) | URL pública HTTPS de respaldo para `programLogo` si el negocio no subió logo propio. |
