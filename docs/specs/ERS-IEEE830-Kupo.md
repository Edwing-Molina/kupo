# Especificación de Requisitos de Software (ERS) — Kupo

## Ficha del Documento

| Fecha | Revisión | Autor(es) | Verificado por | Resumen de Cambios |
| :--- | :--- | :--- | :--- | :--- |
| 08/12/2026 | v1.0 / v1.1 | Edwing Molina | Edwing Molina | Línea base inicial de Kupo (`RF01`–`RF12`, `RNF01`–`RNF10`). |
| 18/12/2026 | v1.2 | Edwing Molina | Edwing Molina | Incorporación de recuperación de contraseña por correo electrónico / SMTP (`RF13`). |
| 28/12/2026 | v2.0 | Edwing Molina | Equipo de Agentes (`architect`, `security-auditor`) | Integración nativa de **Apple Wallet (`.pkpass`, PassKit Web Service, APNs)** y **Google Wallet (Google Wallet API, *skinny* Save JWT)** para Tarjeta de Sellos por negocio con cupones activos en el reverso, ubicación principal del local para geofencing nativo, notificaciones push nativas (`RF14`–`RF19`, `RNF11`–`RNF12`) y endurecimiento criptográfico/operativo tras V&V de Fase 1. |
| 28/12/2026 | v2.1 | Edwing Molina | Equipo de Agentes (`architect`, `security-auditor`, `verifier`) | Personalización visual de pases Wallet y portal web (**logo propio**, **hero banner**, **`secondaryLoyaltyPoints`** de cupones al frente y **`linksModuleData`**), más almacenamiento optimizado **S3/Cloudflare R2** con redimensionado/compresión automática, eliminación EXIF, claves inmutables SHA-256 y `Cache-Control: immutable` (`RF20`, ampliación `RF11`/`RF14`/`RF16`, `RNF13`). |
| 30/12/2026 | v2.2 | Edwing Molina | Equipo de Agentes (`architect`, `security-auditor`, `verifier`) | Redirección automática de usuarios con sesión activa fuera de la app hacia su panel correspondiente con continuidad de refresco de sesión (`RF21`), y botón de **acceso directo / instalación PWA** hacia `/login` en el home de cada rol (`RF22`, `RNF14`, Apéndice `C8`–`C9`). |
| 30/12/2026 | v2.3 | Edwing Molina | Equipo de Agentes (`architect`, `security-auditor`, `verifier`) | Mejora de selección de ubicación con **pegado/resolución anti-SSRF de enlaces Google Maps (`maps_url`)**, **mapa interactivo Leaflet/OSM con pin arrastrable y buscador de direcciones** detrás de una abstracción desacoplada preparada para Google Maps Platform, y visualización de **dirección + botón "Cómo llegar"** en **Mis Sellos** del Portal del Cliente y en Google Wallet (`RF23`, ampliaciones `RF11`/`RF14`/`RF16`, `RNF15`, Apéndice `C10`). |

---

## 1. Introducción

### 1.1 Propósito
El presente documento tiene como propósito definir de forma completa, clara y verificable los requisitos funcionales, no funcionales y de interfaces externas para el desarrollo y evolución de **Kupo**, una aplicación web (Frontend y Backend) orientada a negocios físicos para la gestión de programas de lealtad basados en sellos/visitas, cupones de descuento o recompensa y tarjetas digitales nativas en **Apple Wallet** y **Google Wallet**.

Este documento está dirigido al equipo de desarrollo (arquitectura, backend, frontend, seguridad y QA) como contrato base para el diseño técnico (`02-adr-design`), la implementación dirigida por pruebas (`03-tdd-implement`) y la verificación de calidad (`04-qa-verify`).

### 1.2 Alcance
El producto de software a desarrollar se denomina **Kupo**.

**Qué hará el sistema (hasta v2.3):**
- Permitirá que múltiples negocios físicos se registren y operen de forma independiente dentro de la misma plataforma (arquitectura multi-negocio / multi-tenant).
- Permitirá a cada **Administrador** configurar su programa de lealtad por sellos/visitas, la ubicación física principal (pegando su **enlace oficial de Google Maps `maps_url`**, buscando dirección o arrastrando un pin en mapa interactivo desacoplado con Leaflet/OpenStreetMap preparado para enchufar Google Maps Platform a futuro), color de marca e **imágenes optimizadas de marca (logo y banner hero)** alojadas en Object Storage S3/Cloudflare R2 con caché inmutable, gestionar cuentas de **Recepción**, crear cupones flexibles (porcentaje, monto fijo o recompensa personalizada), revocar cupones y consultar el resumen de actividad de su negocio.
- Permitirá al personal de **Recepción** registrar clientes en mostrador, identificarlos mediante **código QR** (desde el portal web o desde Apple/Google Wallet) o **número de teléfono**, otorgar sellos por visita y confirmar la redención de cupones de forma atómica e idempotente.
- Permitirá a los **Clientes** registrarse por autoservicio, recuperar su contraseña por correo electrónico (también disponible para personal activo), visualizar su código QR personal, consultar su progreso de sellos por negocio (incluyendo la **dirección visible del local y acceso directo "Cómo llegar" en Google Maps** dentro de **Mis Sellos**) y consultar sus cupones disponibles e historial.
- Permitirá a los **Clientes** guardar en un toque su **Tarjeta de Sellos de cada negocio** en **Apple Wallet (`.pkpass`)** y **Google Wallet**, mostrando en el frente su código QR personal y progreso de sellos, y en el reverso/detalles hasta 10 cupones activos vigentes (personales y públicos) de ese negocio (con enlace a la ficha oficial de Google Maps del local cuando esté configurada).
- Permitirá **actualizaciones y notificaciones push nativas sin app móvil**:
  - Notificaciones automáticas en pantalla de bloqueo por **proximidad al local** (geofencing nativo de iOS y Android) cuando el negocio tenga configurada su ubicación principal.
  - Actualización automática y notificación push al recibir sellos, ganar una recompensa o cambiar el estado de cupones.
  - Notificación push nativa cuando el cliente tenga **cupones próximos a vencer** (ventana por defecto de 24 horas antes del vencimiento, configurable por variable de entorno).
- Garantizará **continuidad de sesión y experiencia tipo app instalada (PWA)**:
  - Redirigirá automáticamente a cualquier usuario autenticado que navegue a rutas de invitado (`/`, `/login`, registro, recuperación sin token o rutas inexistentes `*`) hacia el panel correspondiente a su rol (`/app`, `/reception` o `/admin`), renovando de forma transparente el `access_token` expirado cuando el `refresh_token` siga vigente (`RF21`).
  - Ofrecerá un botón de **acceso directo / instalación PWA** en el home de cada rol (Cliente, Recepción y Administrador) apuntando a `/login` en modo `standalone`, con diálogo nativo en navegadores compatibles (Chromium) y guía paso a paso + copiado de enlace en iOS Safari y otros navegadores (`RF22`).

**Qué NO hará el sistema en esta versión (Fuera de alcance v2.3):**
- Activación productiva de facturación/SDK de Google Maps Places API (en `v2.3` el frontend queda arquitectónicamente desacoplado detrás de interfaces `LocationProvider` / `LocationMapPicker` para enchufar Google Maps con API Key en el futuro sin cambiar `AdminPage` ni el backend; la implementación activa por defecto opera a $0 con Leaflet + OpenStreetMap + resolución segura de enlaces de Google Maps).
- Operación completamente *offline* (lectura/cola de redenciones o sellos sin conexión a Internet) ni notificaciones Web Push en navegador (las notificaciones push operan vía Apple/Google Wallet).
- Embebido remoto de imágenes S3/R2 dentro del ZIP `.pkpass` de Apple Wallet (en `v2.1` el logo/hero en Object Storage personaliza Google Wallet `RF16` y el portal web `RF11`; Apple `.pkpass` continúa usando los recursos generados en memoria por `brand_color`).
- Generación de pases individuales separados por cada cupón (en v2.0 los cupones activos del negocio se muestran integrados en el reverso/detalles de la Tarjeta de Sellos del negocio).
- Configuración de múltiples sucursales/ubicaciones simultáneas por negocio (en v2.0 se soporta una ubicación principal por negocio).
- Acumulación de puntos por monto de compra o niveles VIP (se contemplan para evoluciones futuras del sistema de lealtad).
- Acumulación de múltiples cupones (*stacking*) en una misma redención.
- Anulación o reverso de sellos o redenciones ya confirmadas por error en mostrador.
- Integración directa con terminales punto de venta (POS) o pasarelas de pago.
- Notificaciones masivas por SMS/WhatsApp o aplicaciones móviles nativas (iOS/Android).

### 1.3 Personal Involucrado

| Nombre | Rol | Categoría Profesional | Responsabilidad | Contacto |
| :--- | :--- | :--- | :--- | :--- |
| Edwing Molina | Analista, Arquitecto y Desarrollador Full-Stack | Ingeniería de Software | Especificación ERS, diseño de arquitectura, desarrollo Frontend/Backend, pruebas y despliegue de Kupo | a23216377@alumnos.uady.mx |

### 1.4 Definiciones, Acrónimos y Abreviaturas

| Término / Acrónimo | Definición / Significado |
| :--- | :--- |
| **ERS** | Especificación de Requisitos de Software (traducción de SRS, *Software Requirements Specification*). |
| **RF** | Requerimiento Funcional. |
| **RNF** | Requerimiento No Funcional. |
| **Kupo** | Aplicación web multi-negocio de gestión de programas de lealtad por sellos, cupones y pases nativos Wallet para comercios físicos. |
| **Multi-tenant / Multi-negocio** | Capacidad del sistema para dar servicio a múltiples negocios independientes aislando estrictamente sus datos mediante un identificador de negocio (`business_id`). |
| **Sello / Visita** | Unidad de progreso registrada por Recepción cuando un cliente realiza una visita válida en un negocio físico. |
| **Redención** | Acción confirmada por Recepción mediante la cual se consume un cupón válido para un cliente específico. |
| **Idempotencia** | Propiedad que garantiza que reintentar la misma operación con la misma clave (`Idempotency-Key` o clave natural en BD) produce el mismo resultado sin duplicar efectos (sin doble sello, doble redención ni doble notificación). |
| **QR** | Código de respuesta rápida (*Quick Response*) asociado al perfil del cliente (`qr_token` opaco) para su escaneo rápido en mostrador. |
| **UTC** | Tiempo Universal Coordinado (*Coordinated Universal Time*), estándar único para almacenar y comparar fechas en el sistema. |
| **ISO 4217** | Estándar internacional de códigos de moneda de 3 letras (ej. `MXN`, `USD`). |
| **SMTP** | *Simple Mail Transfer Protocol*, protocolo utilizado para el envío de correos transaccionales de recuperación de contraseña. |
| **`.pkpass`** | Paquete ZIP en memoria firmado criptográficamente (SHA-1 `manifest.json` por exigencia del estándar PassKit + firma PKCS#7/CMS `signature`) que representa un pase nativo de Apple Wallet (`storeCard`). |
| **PassKit Web Service** | Protocolo HTTP oficial de Apple Wallet (5 endpoints `v1`) que permite a los dispositivos iOS registrar su `pushToken`, consultar pases actualizados y descargar el `.pkpass` más reciente. |
| **APNs** | *Apple Push Notification service*, servicio HTTP/2 de Apple utilizado para notificar silenciosamente a iOS que un pase `.pkpass` fue actualizado. |
| **Google Wallet API** | API REST oficial de Google (`walletobjects/v1`) para crear/actualizar clases (`LoyaltyClass`), objetos (`LoyaltyObject`) y enviar mensajes push nativos (`TEXT_AND_NOTIFY`). |
| **Skinny Save JWT** | Token JWT firmado con RS256 (Google Cloud Service Account) que referencia únicamente `{ "id": "<object_id>" }` (sin PII ni `qr_token` en la URL) dentro de `https://pay.google.com/gp/v/save/<jwt>`. |
| **Geofencing / Relevancia por ubicación** | Capacidad nativa de Apple Wallet y Google Wallet de mostrar una notificación en pantalla de bloqueo cuando el dispositivo entra en la proximidad geográfica (`latitude`, `longitude` WGS 84) del local del negocio. |
| **WGS 84** | Sistema geodésico mundial estándar para representar coordenadas geográficas (`latitude` ∈ `[-90, 90]`, `longitude` ∈ `[-180, 180]`). |
| **Pase Wallet Activo** | En Apple Wallet: pase emitido que cuenta con al menos 1 registro de dispositivo (`pushToken`) activo en PassKit. En Google Wallet: `LoyaltyObject` emitido y registrado en `wallet_passes`. |
| **Object Storage S3 / R2** | Almacenamiento de objetos compatible con API S3 (Signature Version 4), orientado a **Cloudflare R2** ($0 egress) o proveedores equivalentes, para alojar imágenes optimizadas (`logo` y `hero`) con nombres inmutables por hash y `Cache-Control: public, max-age=31536000, immutable`. |
| **PWA (*Progressive Web App*)** | Aplicación web instalable en la pantalla de inicio o escritorio mediante Web App Manifest (`site.webmanifest`), íconos PNG y Service Worker, que se abre en ventana propia (`display: standalone`) sin barra de direcciones. |
| **Modo `standalone`** | Modo de ejecución en el que el usuario abrió Kupo desde el acceso directo instalado en su dispositivo (`display-mode: standalone` o `navigator.standalone === true`). |
| **`beforeinstallprompt`** | Evento estándar de navegadores Chromium (Android Chrome, Desktop Chrome/Edge/Brave) que permite disparar el diálogo nativo de instalación PWA al pulsar un botón de la interfaz. |
| **Service Worker (`sw.js`)** | Script de ciclo de vida del navegador requerido para habilitar la instalabilidad PWA; en Kupo opera sin almacenar jamás respuestas de `/api/*` ni datos autenticados (`RNF14`). |
| **Enlace de Google Maps (`maps_url`)** | URL oficial HTTPS perteneciente exclusivamente a dominios verificados de Google Maps (`google.com/maps...`, `maps.google.com...`, `maps.app.goo.gl/...`, `goo.gl/maps/...`) asociada a un negocio para abrir su ficha real (fotos, horarios, reseñas e indicaciones) desde el portal del cliente y Google Wallet. |
| **Geocodificación / Geocodificación Inversa** | Conversión de una dirección textual a coordenadas WGS 84 (`lat`, `lng`) y viceversa, ejecutada en frontend detrás de una interfaz desacoplada (`LocationSearchProvider`) para intercambiar proveedores (OpenStreetMap Nominatim/Photon hoy, Google Places API a futuro). |
| **Anti-SSRF (*Server-Side Request Forgery*)** | Conjunto de controles defensivos (allowlist estricta de hosts HTTPS, validación por salto `CheckRedirect`, bloqueo de IPs privadas/loopback/link-local/metadata a nivel de socket y timeout estricto) aplicados al resolver enlaces cortos de Google Maps en el backend (`RNF15`). |

### 1.5 Referencias

| Título del Documento | Autor / Organización | Fecha / Versión |
| :--- | :--- | :--- |
| Standard IEEE 830-1998 (*Recommended Practice for Software Requirements Specifications*) | IEEE Computer Society | 1998 |
| Guía de Orquestación y Arquitectura de `cupones-app` (`AGENTS.md`) | Edwing Molina | 2026 / v1.0 |
| Reglas de Clean Architecture y Guardrails de Dominio (`.agents/rules/`) | Edwing Molina | 2026 / v1.0 |
| Apple Wallet Developer Guide & PassKit Web Service Reference | Apple Inc. | Vigente |
| Google Wallet API — Loyalty Cards (`LoyaltyClass` / `LoyaltyObject`) & Push Notifications | Google LLC | Vigente |

### 1.6 Panorama General
Este documento se organiza en cuatro secciones principales conforme al estándar IEEE 830-1998:
- **Sección 1 (Introducción):** Establece propósito, alcance, responsables, glosario y referencias.
- **Sección 2 (Descripción General):** Presenta la perspectiva de Kupo, sus funciones principales, perfiles de usuario, restricciones y supuestos.
- **Sección 3 (Requisitos Específicos):** Detalla las interfaces externas, los requerimientos funcionales (`RF01`–`RF23`) y los requerimientos no funcionales (`RNF01`–`RNF15`).
- **Sección 4 (Apéndices):** Incluye la matriz de trazabilidad entre requisitos, el catálogo de errores clasificado por capa y los escenarios de aceptación verificables (Given/When/Then) para la evolución `v1.2`–`v2.3`.

---

## 2. Descripción General

### 2.1 Perspectiva del Producto
**Kupo** es una aplicación web completa e independiente diseñada bajo un modelo cliente-servidor:
- **Backend:** Servicio web REST en **Go 1.27+** (`net/http` estándar) estructurado con **Clean Architecture** (`domain`, `application`, `infrastructure`), desplegado de forma stateless en **Google Cloud Run** con persistencia relacional transaccional en **PostgreSQL (Neon)** vía `pgx/v5`.
- **Frontend:** Aplicación web responsive (React + TypeScript + Vite + Tailwind CSS) desplegada en **Cloudflare Pages**, accesible desde navegadores móviles (para Clientes y Recepción) y de escritorio/tablet (para Recepción y Administrador).
- **Integraciones externas opcionales (degradación limpia):**
  - Servidor **SMTP** para correos de recuperación de contraseña (`RF13`).
  - **Apple Wallet** (generación `.pkpass`, PassKit Web Service y **APNs** HTTP/2) y **Google Wallet API** (`walletobjects/v1` + *skinny* JWT RS256) para pases nativos y notificaciones push (`RF15`–`RF19`).
  - **Cloud Scheduler / Cron externo** para invocar el endpoint interno idempotente de alertas de cupones próximos a vencer (`RF19`).
  - **Object Storage S3-compatible (Cloudflare R2 recomendado)** para almacenar logos y banners hero optimizados por negocio con caché inmutable (`RF20`).

Kupo no depende de un ERP ni de un sistema POS externo para operar; funciona como plataforma autosuficiente para negocios físicos que desean digitalizar sus tarjetas de sellos, cupones y pases en billeteras móviles nativas.

### 2.2 Funcionalidad del Producto
Las funciones principales de Kupo se agrupan en siete módulos de negocio:

1. **Gestión de Negocios, Ubicación y Accesos:** Registro autoservicio de negocios (Administrador), configuración de ubicación principal y apariencia del pase, autenticación de los tres roles, recuperación de contraseña por correo y alta/desactivación de cuentas de Recepción.
2. **Gestión de Clientes:** Registro de clientes por autoservicio o desde mostrador (Recepción), generación de código QR personal opaco e identificación por QR o teléfono.
3. **Programa de Lealtad por Sellos:** Configuración de meta de sellos y recompensa por negocio, registro de visitas en mostrador y emisión automática de cupón de lealtad al completar la tarjeta (FEFO/FIFO).
4. **Gestión de Cupones Flexibles:** Creación de cupones de campaña o de lealtad con tres tipos de beneficio (porcentaje, monto fijo o recompensa personalizada), validación/preview sin consumo y revocación.
5. **Redención y Seguimiento:** Confirmación atómica e idempotente de redenciones en mostrador por Recepción y consulta de historial/métricas básicas.
6. **Recuperación de Acceso:** Solicitud y restablecimiento seguro de contraseña con tokens de un solo uso vía correo electrónico.
7. **Billeteras Digitales Nativas (Apple Wallet y Google Wallet) y Push:** Emisión en un toque de la Tarjeta de Sellos del negocio (con QR personal al frente y cupones activos en el reverso), geofencing nativo con la ubicación del negocio, actualización push ante cambios de sellos/cupones y alertas push nativas de cupones próximos a vencer.

```mermaid
flowchart LR
    Admin["Administrador"]
    Recep["Recepción"]
    Client["Cliente"]
    Cron["Cloud Scheduler / Cron"]

    Admin --> F1["Registrar Negocio, Ubicación y Programa de Sellos"]
    Admin --> F2["Gestionar Cuentas de Recepción"]
    Admin --> F3["Crear y Revocar Cupones"]
    Admin --> F4["Consultar Historial y Resumen"]

    Recep --> F5["Registrar e Identificar Cliente (QR / Teléfono)"]
    Recep --> F6["Registrar Sello / Visita (+ Push Wallet)"]
    Recep --> F7["Validar y Confirmar Redención (+ Push Wallet)"]

    Client --> F8["Registrarse y Recuperar Contraseña"]
    Client --> F9["Mostrar QR y Consultar Sellos / Cupones"]
    Client --> F10["Guardar Tarjeta en Apple / Google Wallet"]

    Cron --> F11["Disparar Alertas Push de Cupones por Vencer"]
```

### 2.3 Características y Perfiles de los Usuarios

| Tipo de Usuario | Nivel de Formación / Experiencia | Actividades Principales en el Sistema |
| :--- | :--- | :--- |
| **Administrador** | Básico / Medio (dueño o encargado de negocio físico) | Registra su negocio, configura la meta de sellos, recompensas, ubicación física principal y color de marca del pase; crea/desactiva cuentas de Recepción; crea y revoca cupones; consulta métricas e historial de redenciones de su negocio. |
| **Recepción** | Básico (personal de caja o mostrador) | Da de alta clientes en mostrador, escanea el QR del cliente (desde la web o desde Apple/Google Wallet) o lo busca por teléfono, registra visitas/sellos, valida cupones y confirma la redención física de cupones. |
| **Cliente** | Básico (consumidor final desde smartphone) | Se registra por autoservicio, inicia sesión o recupera su contraseña, muestra su código QR personal en el negocio, consulta su avance de sellos y cupones, guarda su tarjeta de sellos en Apple Wallet o Google Wallet y recibe notificaciones push nativas. |
| **Planificador Externo (Sistema)** | Automatizado (Cloud Scheduler / GitHub Actions) | Invoca periódicamente el endpoint interno autenticado de alertas de vencimiento de cupones (`RF19`). |

### 2.4 Restricciones
- **Arquitectura y lenguaje Backend:** Desarrollado en **Go 1.23+** (actualmente Go 1.27+) con librería estándar `net/http`, siguiendo estrictamente **Clean Architecture** (`internal/domain`, `internal/application`, `internal/infrastructure`).
- **Persistencia:** Base de datos relacional **PostgreSQL** con transacciones ACID y control de concurrencia.
- **Precisión financiera, geográfica y temporal:**
  - Prohibido el uso de punto flotante (`float64`) para dinero; montos almacenados en enteros (`int64`, centavos) con código de moneda ISO 4217.
  - Las coordenadas geográficas (`latitude`, `longitude`) se validan estrictamente dentro de WGS 84 (`[-90, 90]` y `[-180, 180]`, sin `NaN`/`Inf`, siempre en pareja opcional con punteros) y se usan exclusivamente para geolocalización del negocio (nunca en aritmética monetaria).
  - Todas las fechas se almacenan y comparan en **UTC**.
- **Roles cerrados:** El sistema contempla exclusivamente los roles de usuario `Administrador`, `Recepción` y `Cliente`.
- **Operación web, HTTPS y billeteras nativas:**
  - La interfaz web debe operar sobre HTTPS en producción para el acceso a la cámara QR y el protocolo Apple PassKit Web Service.
  - Apple Wallet exige paquetes `.pkpass` firmados con certificado Pass Type ID + WWDR válidos; Google Wallet exige firma RS256 con Service Account de Google Cloud y limita el envío de notificaciones push (`TEXT_AND_NOTIFY`) a un máximo de **3 cada 24 horas por `LoyaltyObject`** (cuota compartida entre `RF18` y `RF19`, contabilizada atómicamente en PostgreSQL).
- **Despliegue Stateless y CPU throttling en Cloud Run:**
  - Ninguna tarea periódica (como alertas de vencimiento) debe depender de un timer permanente en memoria; debe ejecutarse mediante invocación externa idempotente en lotes acotados (`RF19`) compatibles con `WriteTimeout`.
  - El despacho no bloqueante de actualizaciones push (`RF18`) debe diseñarse de forma compatible con el modelo de CPU de Google Cloud Run (sin pérdida silenciosa por CPU throttling ni goroutines descontroladas).

### 2.5 Suposiciones y Dependencias
- Los negocios y clientes cuentan con conexión estable a Internet al momento de registrar visitas, redimir cupones o agregar/actualizar pases Wallet.
- El dispositivo utilizado por Recepción cuenta con cámara para escaneo de QR (con búsqueda por teléfono E.164 como mecanismo alterno).
- Existe una instancia operativa de PostgreSQL accesible desde el backend Go.
- Las credenciales externas (SMTP, certificados Apple Pass Type ID/WWDR/APNs, `WALLET_TOKEN_SECRET`, Google Wallet Issuer ID/Service Account, Object Storage `S3_*` e `INTERNAL_JOB_SECRET`) se suministran en producción mediante variables de entorno o Secret Manager. Si las credenciales de un proveedor externo no están configuradas, el sistema opera con **degradación limpia** sin fallar el arranque ni afectar el resto de funcionalidades.
- Los requisitos descritos en esta versión `v2.3` constituyen la línea base aprobada para el diseño técnico (`02-adr-design`) y la implementación TDD (`03-tdd-implement`).

---

## 3. Requisitos Específicos

### 3.1 Requisitos de Interfaces Externas

#### 3.1.1 Interfaces de Usuario
- **Transversal a todos los roles (Enrutamiento de Sesión y Acceso Directo PWA, `v2.2`):**
  - Todo usuario con sesión activa (o `refresh_token` vigente) que intente abrir `/`, `/login`, `/register/*`, `/forgot-password`, `/reset-password` sin `?token=` o una ruta inexistente (`*`) es redirigido automáticamente a su panel (`/app`, `/reception` o `/admin`) sin mostrar formularios de acceso.
  - En el home de cada rol (`/app`, `/reception` y `/admin`) se muestra un botón claro para **agregar acceso directo / instalar Kupo** apuntando a `/login` en modo `standalone`, oculto automáticamente cuando la app ya se ejecuta instalada.
- **Portal del Cliente (Mobile-first):**
  - Pantallas de registro, inicio de sesión y recuperación/restablecimiento de contraseña (`/forgot-password`, `/reset-password`). En `/reset-password` el token recibido por URL se limpia inmediatamente del historial del navegador (`history.replaceState`) y se sirve con `Referrer-Policy: no-referrer`.
  - Tarjeta digital con código QR personal visible a pantalla completa para facilitar el escaneo.
  - Vista de negocios donde participa (**Mis Sellos**) con barra/cuadrícula visual de sellos acumulados vs. meta, **dirección legible del negocio y botón "Cómo llegar" (Google Maps)** cuando exista ubicación o `maps_url` configurado (`RF11`/`RF23`), y botones de un toque **“Añadir a Apple Wallet”** y/o **“Añadir a Google Wallet”** (visibles únicamente cuando el proveedor correspondiente esté habilitado en el backend).
  - Lista de cupones activos (de campaña y de lealtad ganados) con estado, vigencia y condiciones.
- **Panel de Recepción (Móvil / Tablet / Escritorio):**
  - Escáner de cámara QR integrado (compatible con el QR mostrado tanto en la web como en el pase nativo de Apple/Google Wallet) y barra de búsqueda rápida por número de teléfono.
  - Vista rápida del perfil del cliente: sellos actuales en el negocio y cupones redimibles.
  - Botones claros de acción con confirmación visual: *“Registrar visita (+1 sello)”*, *“Registrar cliente rápido”* y *“Validar / Confirmar redención”*.
  - Opción de ingresar monto de compra cuando el cupón sea de porcentaje o monto fijo para visualizar el descuento calculado antes de confirmar.
- **Panel de Administrador (Escritorio / Responsive):**
  - Gestión del perfil del negocio, **ubicación principal del local** mediante selector visual en dos pestañas (buscador de direcciones + **mapa interactivo con pin arrastrable** Leaflet/OSM desacoplado + GPS, o pegado de **enlace de Google Maps `maps_url`**), sin captura manual de latitud/longitud, con **vista previa en vivo** de cómo lo verá el cliente, dirección visible y mensaje de proximidad para geofencing (`RF14`/`RF23`), **color de marca** e **imágenes de marca optimizadas (logo y banner hero)** alojadas en Object Storage S3/R2.
  - Configuración del programa de sellos.
  - Alta, listado y activación/desactivación de cuentas de Recepción.
  - Formulario de creación de cupones (selección de tipo de beneficio, modalidad, vigencia, límites y condiciones) y acción de revocación.
  - Vista de resumen e historial filtrable de sellos otorgados y cupones redimidos.

#### 3.1.2 Interfaces de Hardware
- **Clientes:** Smartphone con navegador web moderno y pantalla capaz de mostrar un código QR legible; opcionalmente dispositivo iOS con Apple Wallet o Android con Google Wallet para guardar pases nativos y recibir notificaciones push / de proximidad.
- **Recepción:** Smartphone, tablet o computadora con navegador web; cámara trasera o webcam opcional para lectura de QR (con teclado/pantalla táctil como alternativa para captura de teléfono).
- **Administrador:** Computadora, tablet o smartphone con navegador web y conexión a Internet.

#### 3.1.3 Interfaces de Software
- **Navegadores compatibles:** Versiones recientes de Google Chrome, Mozilla Firefox, Microsoft Edge y Safari (iOS/macOS).
- **Motor de base de datos:** PostgreSQL 15 o superior (Neon en producción), conectado mediante `pgx/v5` con consultas 100% parametrizadas.
- **Runtime Backend:** Go 1.23+ (toolchain Go 1.27+) compilado a binario nativo (Linux/Windows/Docker distroless).
- **Servicios Externos Opcionales:**
  - Servidor SMTP estándar (`STARTTLS` / `net/smtp` con `net.Dialer` y timeout por contexto) para recuperación de contraseña.
  - Apple APNs HTTP/2 (`https://api.push.apple.com` / `https://api.sandbox.push.apple.com`, TLS ≥ 1.2) para notificaciones push de actualización de pases `.pkpass`.
  - Google Wallet REST API (`https://walletobjects.googleapis.com/walletobjects/v1`, TLS ≥ 1.2) con autenticación OAuth 2.0 Service Account dedicada (`wallet_object.issuer`).
  - Object Storage S3-compatible (**Cloudflare R2** recomendado, Signature Version 4 sobre HTTPS TLS ≥ 1.2 sin redirecciones automáticas) para imágenes optimizadas de marca (`logo` y `hero`).

#### 3.1.4 Interfaces de Comunicación
- Comunicación Frontend ↔ Backend mediante **API REST** sobre **HTTPS (TLS 1.2+)** usando formato **JSON (`application/json; charset=utf-8`)**.
- Emisión de pase Apple Wallet mediante `POST /api/v1/customer/wallet/apple/{business_id}` (protegido por CSRF y cookies de sesión) retornando el binario `Content-Type: application/vnd.apple.pkpass` con `Content-Disposition: attachment; filename="<serial>.pkpass"`.
- Autenticación de sesiones web mediante JWT `HS256` y Refresh Tokens rotativos en cookies `HttpOnly; Secure; SameSite=Lax`, con `csrfMiddleware` fail-closed en todas las rutas de navegador. La ruta `POST /api/v1/admin/business/assets/{kind}` **no** está exenta de `csrfMiddleware`: mantiene intactas las validaciones de `Origin`, `Sec-Fetch-Site` y cookies, y únicamente permite `Content-Type: multipart/form-data` (validado con `mime.ParseMediaType`) de forma exclusiva para ese endpoint.
- Exención estricta de `csrfMiddleware` **únicamente** por prefijo exacto para las dos superficies máquina-a-máquina que **jamás** leen cookies de sesión:
  1. `/api/v1/wallet/apple/v1/` (Apple PassKit Web Service, autenticado con `Authorization: ApplePass <authenticationToken>`).
  2. `/api/v1/internal/jobs/` (endpoint interno de tareas programadas, autenticado con `X-Internal-Job-Secret` validado en tiempo constante y rechazando solicitudes con cabeceras de navegador `Origin` o `Sec-Fetch-Site`).
- Soporte de cabecera `Idempotency-Key` en operaciones mutables críticas (otorgamiento de sellos y redención de cupones).

---

### 3.2 Requerimientos Funcionales

#### RF01 — Registro de Negocio y Cuenta de Administrador

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF01` |
| **Nombre del Requerimiento** | Registro de Negocio y Cuenta de Administrador |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir que un dueño de negocio se registre por autoservicio creando simultáneamente un nuevo negocio (`business_id`) y su cuenta inicial con rol `Administrador`. |
| **Entradas / Precondiciones** | Nombre del negocio, moneda por defecto (ISO 4217, ej. `MXN`), zona horaria IANA del negocio (ej. `America/Merida`), nombre del administrador, correo electrónico único y contraseña que cumpla la política de seguridad (`8..128` bytes). |
| **Resultados / Criterios de Aceptación** | Se persisten el negocio y la cuenta `Administrador` de forma atómica con contraseña hasheada. Si el correo ya existe o los datos son inválidos, el sistema rechaza la operación (`409` / `422`) sin crear registros parciales. |
| **RNF Asociados** | `RNF01`, `RNF03`, `RNF04`, `RNF05` |

#### RF02 — Autenticación y Cierre de Sesión

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF02` |
| **Nombre del Requerimiento** | Autenticación y Cierre de Sesión |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá autenticar a los usuarios de los roles `Administrador`, `Recepción` y `Cliente` mediante sus credenciales (correo + contraseña o teléfono + contraseña en el caso de `Cliente`), otorgando acceso únicamente a las funciones y datos permitidos para su rol y negocio. |
| **Entradas / Precondiciones** | Identificador (correo o teléfono según rol) y contraseña; la cuenta debe estar en estado `ACTIVE`. |
| **Resultados / Criterios de Aceptación** | Credenciales válidas emiten sesión/token válido con rol y `business_id` (para Admin/Recepción). Cuentas desactivadas o credenciales inválidas retornan `401 Unauthorized` con mensaje genérico (sin revelar si el usuario existe). |
| **RNF Asociados** | `RNF01`, `RNF03`, `RNF04`, `RNF05` |

#### RF03 — Gestión de Cuentas de Recepción

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF03` |
| **Nombre del Requerimiento** | Gestión de Cuentas de Recepción |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` crear, listar y desactivar (o reactivar) cuentas con rol `Recepción` vinculadas exclusivamente a su propio negocio. |
| **Entradas / Precondiciones** | Usuario autenticado con rol `Administrador`. Para creación: nombre, correo único y contraseña inicial (`8..128` bytes). Para desactivación: ID de la cuenta de Recepción perteneciente al mismo `business_id`. |
| **Resultados / Criterios de Aceptación** | La cuenta creada queda asociada al `business_id` del Administrador. Al desactivar una cuenta de Recepción, su estado pasa a `INACTIVE` y se bloquea inmediatamente cualquier operación o inicio de sesión posterior. Un Administrador no puede ver ni modificar cuentas de otro negocio (`403` / `404`). |
| **RNF Asociados** | `RNF03`, `RNF04`, `RNF05` |

#### RF04 — Registro e Identificación de Clientes

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF04` |
| **Nombre del Requerimiento** | Registro e Identificación de Clientes |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir el registro de `Clientes` con cuenta global única en Kupo tanto por autoservicio web como desde mostrador por `Recepción`, asignando automáticamente un token QR personal opaco único (UUID/ULID no secuencial) y permitiendo su búsqueda posterior mediante código QR o número de teléfono. |
| **Entradas / Precondiciones** | Nombre del cliente, identificador de acceso (número de teléfono normalizado único y/o correo electrónico único) y contraseña que cumpla la política de seguridad (`8..128` bytes). Un mismo cliente podrá acumular tarjetas de sellos independientes en múltiples negocios usando su misma cuenta y QR. |
| **Resultados / Criterios de Aceptación** | Se crea el cliente con un token QR opaco único e inmutable (nunca ID numérico incremental ni teléfono en texto plano). Recepción puede localizar al cliente escaneando su QR (desde el portal web o desde su pase en Apple/Google Wallet) o buscando por su teléfono exacto. Teléfonos o correos duplicados retornan `409 Conflict`. |
| **RNF Asociados** | `RNF01`, `RNF03`, `RNF05` |

#### RF05 — Configuración del Programa de Lealtad por Sellos

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF05` |
| **Nombre del Requerimiento** | Configuración del Programa de Lealtad por Sellos |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` configurar el programa de lealtad por sellos de su negocio, definiendo la meta de sellos requerida (`stamps_goal > 0`), la plantilla de cupón de recompensa que se otorgará al completarla, una vigencia opcional para los sellos acumulados (en días, semanas, meses o años; o sin caducidad) y un límite opcional anti-fraude de sellos por día por cliente. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado (ruta protegida por `RateLimiter`); `stamps_goal` entero positivo (ej. `5`, `8`, `10`), definición del beneficio del cupón recompensa (porcentaje, monto fijo o recompensa personalizada), días de vigencia del cupón otorgado, vigencia opcional de sellos (`stamp_expiration_value > 0` + `stamp_expiration_unit` en `DAYS \| WEEKS \| MONTHS \| YEARS`, o nulo si no caducan) y opcionalmente `max_stamps_per_day` (`>= 1`). |
| **Resultados / Criterios de Aceptación** | La configuración se guarda asociada al `business_id` y marca los pases Wallet emitidos del negocio para sincronización silenciosa (`RF18`). Valores inválidos (`stamps_goal <= 0`, porcentaje fuera de `1..100`, monto fijo `<= 0`, unidad de vigencia inválida) son rechazados con `422 Unprocessable Entity`. |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF07`, `RNF11` |

#### RF06 — Registro de Visita / Sello y Emisión Automática de Recompensa

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF06` |
| **Nombre del Requerimiento** | Registro de Visita / Sello y Emisión Automática de Recompensa |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir a `Recepción` registrar un sello/visita para un cliente identificado por QR o teléfono en su negocio, incrementando de forma atómica e idempotente su contador de sellos (respetando `max_stamps_per_day` según la zona horaria IANA del negocio) y generando automáticamente un cupón personal de lealtad cuando alcance o supere la meta vigente (`stamps_goal`), conservando cualquier sello excedente para el siguiente ciclo. |
| **Entradas / Precondiciones** | Usuario `Recepción` activo y autenticado, negocio con programa de sellos activo, cliente válido (`qr_code` o `phone`) e `Idempotency-Key` obligatoria. |
| **Resultados / Criterios de Aceptación** | En una sola transacción en PostgreSQL: (1) si se reintenta la misma `Idempotency-Key`, devuelve el resultado previo sin sumar otro sello; (2) si se excede `max_stamps_per_day` en el día local del negocio (calculado con su zona horaria IANA), rechaza con `409`; (3) el nuevo sello se registra con su `expires_at` en UTC según la vigencia configurada (o `NULL` si no caduca); (4) contando únicamente sellos no consumidos y vigentes (`expires_at IS NULL OR expires_at > now`), si `active_stamps >= stamps_goal`, se consumen primero los `stamps_goal` sellos más próximos a vencer (FIFO/FEFO), se emite un cupón personal `ACTIVE` vinculado al cliente y al negocio, y se conserva cualquier sello excedente vigente para el siguiente ciclo; (5) tras confirmar la transacción, se dispara de forma no bloqueante la actualización push de los pases Wallet del cliente en ese negocio (`RF18`). |
| **RNF Asociados** | `RNF01`, `RNF02`, `RNF04`, `RNF07`, `RNF11` |

#### RF07 — Creación de Cupones Configurables por el Administrador

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF07` |
| **Nombre del Requerimiento** | Creación de Cupones Configurables por el Administrador |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` crear cupones de campaña propios de su negocio eligiendo el tipo de beneficio (`PERCENTAGE`, `FIXED_AMOUNT` o `FREE_REWARD`), sus condiciones de uso, límites globales y ventana de vigencia en UTC. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado (ruta protegida por `RateLimiter`). Código normalizable (`[A-Z0-9_-]{3,32}`, único por negocio), visibilidad (`is_public`: público para clientes del negocio o privado por código), `discount_type`: (a) `PERCENTAGE` con valor entero `1..100` y opcionales `min_order_amount` y `max_discount_amount`; (b) `FIXED_AMOUNT` con `amount > 0` (`int64`) y moneda ISO 4217; (c) `FREE_REWARD` con título/descripción no vacía. Además: `max_uses > 0`, `starts_at` y `expires_at` en UTC con `expires_at > starts_at`. |
| **Resultados / Criterios de Aceptación** | El cupón se crea en estado `ACTIVE` con código en mayúsculas, `used_count = 0` y asociado al `business_id` (`201 Created`). Una vez creado, sus reglas son **inmutables** (no se edita; solo puede pasar a `REVOKED` mediante `RF10` para preservar la auditoría de redenciones). Si `is_public = true` y ya está vigente (`starts_at <= now`), se dispara de forma no bloqueante la sincronización silenciosa de pases Wallet del negocio para reflejar el nuevo cupón en el reverso (`RF18`); cupones privados (`is_public = false`) o futuros (`starts_at > now`) no disparan fan-out. Códigos duplicados dentro del mismo negocio retornan `409 Conflict`; violaciones de invariantes retornan `422 Unprocessable Entity`. |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF07`, `RNF11` |

#### RF08 — Consulta y Previsualización de Cupón (Sin Consumir)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF08` |
| **Nombre del Requerimiento** | Consulta y Previsualización de Cupón (Sin Consumir) |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir a `Recepción` (y al `Cliente` en su vista) validar si un cupón es elegible y calcular el descuento estimado sobre un monto de compra sin incrementar `used_count` ni registrar una redención. |
| **Entradas / Precondiciones** | Código de cupón (o ID de cupón personal), negocio (`business_id`), cliente objetivo, y cuando aplique descuento monetario: `order_amount > 0` (`int64`) y `currency`. |
| **Resultados / Criterios de Aceptación** | Si el cupón es válido (`ACTIVE`, vigente en `[starts_at, expires_at)` UTC, `used_count < max_uses`, no usado previamente por el cliente, moneda coincidente y `order_amount >= min_order_amount`), retorna `200 OK` con `discount_amount`, `final_amount = max(0, order_amount - discount_amount)` (o descripción de recompensa en `FREE_REWARD`) manteniendo `used_count` sin cambios. De lo contrario retorna el motivo exacto (`404` / `422`). |
| **RNF Asociados** | `RNF01`, `RNF04`, `RNF07` |

#### RF09 — Redención de Cupón Confirmada por Recepción

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF09` |
| **Nombre del Requerimiento** | Redención de Cupón Confirmada por Recepción |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir exclusivamente a `Recepción` confirmar y ejecutar la redención de un cupón de campaña o personal para un cliente identificado por QR o teléfono en su negocio, garantizando atomicidad, idempotencia, respeto al límite global (`max_uses`) y límite de 1 uso por cliente. |
| **Entradas / Precondiciones** | Usuario `Recepción` activo autenticado, identificador de cliente (QR o teléfono), código/ID del cupón del mismo `business_id`, `Idempotency-Key` obligatoria y (para cupones de porcentaje/monto fijo) `order_amount > 0` y `currency`. |
| **Resultados / Criterios de Aceptación** | (1) Si se repite la misma `(coupon_id, customer_id, idempotency_key)`, retorna `200 OK` con la redención original sin volver a incrementar `used_count`. (2) Si el cliente ya redimió el cupón con otra clave, falla con `409 Conflict`. (3) Bajo peticiones concurrentes por el último uso disponible (`max_uses - used_count = 1`), exactamente **1** transacción tiene éxito y el resto falla con `409 Conflict`. (4) Se registra el ID del operador de Recepción que confirmó, el descuento aplicado y la marca temporal `redeemed_at` en UTC. (5) Tras confirmar la transacción, se dispara de forma no bloqueante la actualización de pases Wallet del cliente para remover el cupón ya redimido del reverso (`RF18`). |
| **RNF Asociados** | `RNF01`, `RNF02`, `RNF04`, `RNF05`, `RNF07`, `RNF11` |

#### RF10 — Revocación / Desactivación de Cupones

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF10` |
| **Nombre del Requerimiento** | Revocación / Desactivación de Cupones |
| **Prioridad** | Media |
| **Descripción** | El sistema deberá permitir al `Administrador` revocar un cupón perteneciente a su negocio para impedir nuevas validaciones o redenciones sin eliminar el registro ni su historial previo. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado (ruta protegida por `RateLimiter`) e identificador/código del cupón perteneciente a su `business_id`. |
| **Resultados / Criterios de Aceptación** | El estado del cupón cambia a `REVOKED` (`200 OK`). Revocar un cupón ya revocado es idempotente. Toda validación o redención posterior falla con `ErrCouponRevoked` (`422 Unprocessable Entity`). Tras la revocación (si el cupón era personal o público), se dispara de forma no bloqueante la actualización silenciosa de los pases Wallet afectados (`RF18`). |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF07`, `RNF11` |

#### RF11 — Consulta de QR Personal, Tarjeta de Sellos y Cupones del Cliente

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF11` |
| **Nombre del Requerimiento** | Consulta de QR Personal, Tarjeta de Sellos y Cupones del Cliente |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Cliente` autenticado visualizar su código QR personal (token opaco), consultar su progreso de sellos en cada negocio donde haya registrado visitas, ver sus cupones personales disponibles, ver los cupones de campaña públicos (`is_public = true`) vigentes de los negocios donde esté dado de alta, conocer la disponibilidad de Apple/Google Wallet y consultar su historial de redenciones. |
| **Entradas / Precondiciones** | Usuario `Cliente` autenticado. |
| **Resultados / Criterios de Aceptación** | Retorna exclusivamente la información perteneciente al `customer_id` autenticado: QR personal, lista de tarjetas de sellos (`active_stamps` / `stamps_goal`, `logo_url`, `brand_color`, `address` y `maps_url` efectivo del negocio —priorizando el enlace oficial `maps_url` guardado y cayendo a `https://www.google.com/maps/search/?api=1&query=<lat>,<lng>` si solo hay coordenadas—), cupones personales y cupones de campaña públicos activos de esos negocios (ordenados por expiración), historial de redenciones y banderas de disponibilidad Wallet (`apple_wallet_enabled`, `google_wallet_enabled`). El Cliente no tiene acceso a acciones de redención directa ni a datos de otros clientes. |
| **RNF Asociados** | `RNF01`, `RNF04`, `RNF09` |

#### RF12 — Consulta de Historial y Resumen del Negocio

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF12` |
| **Nombre del Requerimiento** | Consulta de Historial y Resumen del Negocio |
| **Prioridad** | Media |
| **Descripción** | El sistema deberá permitir al `Administrador` consultar un resumen básico de actividad de su negocio (total de sellos otorgados, total de cupones creados/activos, total de redenciones) y un listado paginado de redenciones recientes indicando cliente, cupón, operador de recepción y fecha UTC. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado; parámetros opcionales de paginación (`limit`, `offset`) y filtro por rango de fechas UTC o código de cupón. |
| **Resultados / Criterios de Aceptación** | Retorna únicamente registros pertenecientes al `business_id` del Administrador con respuesta paginada consistente. |
| **RNF Asociados** | `RNF01`, `RNF04` |

#### RF13 — Recuperación de Contraseña por Correo Electrónico (`v1.2`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF13` |
| **Nombre del Requerimiento** | Recuperación de Contraseña por Correo Electrónico |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir a cualquier usuario registrado con correo electrónico (`Administrador`, `Recepción` activa o `Cliente`) solicitar un enlace de recuperación de contraseña de un solo uso enviado por correo electrónico (SMTP) y establecer una nueva contraseña revocando inmediatamente sus sesiones de refresh previas. |
| **Entradas / Precondiciones** | Solicitud (`POST /api/v1/auth/forgot-password`, con rate limit por IP): correo electrónico sintácticamente válido (formato inválido retorna `422 VALIDATION_ERROR`). Confirmación (`POST /api/v1/auth/reset-password`, con rate limit por IP): token opaco de recuperación y nueva contraseña de **8 a 128 bytes** (fuera de rango retorna `400 WEAK_PASSWORD`). En `ENV=production`, si SMTP no está configurado, ambos endpoints responden `503 UNAVAILABLE` (fail-closed, prohibido usar `LogSender` en producción). |
| **Resultados / Criterios de Aceptación** | (1) Resolución de cuenta: busca primero en `staff_users` con estado `ACTIVE`; si no existe un staff activo con ese correo (incluyendo si el staff está `INACTIVE`), evalúa `customers`. Si no existe ninguna cuenta elegible, responde `200 OK` con mensaje genérico (anti-enumeración) sin crear token ni enviar correo. (2) Si existe cuenta elegible, en una transacción se invalidan tokens previos no usados del usuario y se persiste el hash SHA-256 de un token opaco (`crypto/rand`) con vigencia de **30 minutos** UTC; el envío SMTP se ejecuta con `context.WithTimeout` estricto (≤ 5 s) — en `ENV=development` sin SMTP se permite fallback de log local, **nunca** en `ENV=production` — y ante un error/timeout SMTP se registra el fallo interno sin PII/token respondiendo `200 OK` uniforme al cliente (sin oráculo de existencia). (3) Al confirmar en `reset-password` con token vigente y nueva contraseña válida (`8..128` bytes), en una sola transacción se consume atómicamente el token (`used_at`), se actualiza el hash Argon2id y se revocan todos los `refresh_tokens` activos del usuario (los access JWT previos expiran en ≤ 15 min por ADR 0003). (4) Tokens inexistentes, expirados o ya consumidos retornan `400 INVALID_RESET_TOKEN`. |
| **RNF Asociados** | `RNF01`, `RNF03`, `RNF05`, `RNF11` |

#### RF14 — Configuración de Ubicación Principal y Apariencia del Pase del Negocio (`v2.0` / `v2.3`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF14` |
| **Nombre del Requerimiento** | Configuración de Ubicación Principal y Apariencia del Pase del Negocio |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` consultar (`GET /api/v1/admin/business/profile`) y actualizar (`PUT /api/v1/admin/business/profile`) la ubicación física principal de su negocio (coordenadas WGS 84, dirección legible, enlace oficial de Google Maps `maps_url` y mensaje de proximidad para geofencing en Apple/Google Wallet) y el color de marca del pase digital. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado (ruta `PUT` protegida por `RateLimiter`). Campos opcionales: pareja de coordenadas mediante punteros opcionales `latitude` ∈ `[-90, 90]` y `longitude` ∈ `[-180, 180]` (ambos presentes o ambos `null`, rechazando `NaN`/`Inf`), `address` (texto opcional ≤ **200 runes Unicode** tras `TrimSpace`), `maps_url` (URL opcional ≤ **500 runes** tras `TrimSpace`, esquema `https://` estricto y perteneciente exclusivamente a hosts oficiales de Google Maps; `null` o vacío limpia el enlace), `relevant_text` (texto opcional ≤ **120 runes Unicode** tras `TrimSpace`; si se omite al tener coordenadas, se genera el default truncado a ≤ 120 runes: `"¡Estás cerca de <Nombre>! Muestra tu tarjeta Kupo"`), y `brand_color` (opcional; si es cadena, debe cumplir `^#[0-9A-Fa-f]{6}$` normalizado a mayúsculas; si es `null` o vacío, restaura el color institucional Kupo por defecto). |
| **Resultados / Criterios de Aceptación** | (1) Coordenadas fuera de rango, `NaN`/`Inf`, solo una coordenada sin su pareja, longitudes mayores al límite en runes, cualquier carácter de control Unicode (`unicode.IsControl`) o caracteres BiDi override (`U+202A–U+202E`, `U+2066–U+2069`) en `address`/`relevant_text`/`maps_url`, `maps_url` fuera de la allowlist de Google Maps o con esquema distinto de `https://`, o `brand_color` inválido se rechazan con `422 Unprocessable Entity`. (2) Al guardar exitosamente (`200 OK`), los cambios se asocian estrictamente al `business_id` del Administrador y se dispara de forma no bloqueante la sincronización silenciosa de pases Wallet existentes del negocio (`RF18`). (3) Enviar `latitude: null` y `longitude: null` desactiva el geofencing del negocio sin eliminar pases existentes, permitiendo conservar o limpiar `address`, `maps_url` y `relevant_text` de forma independiente. (4) `logo_url` y `hero_image_url` son **estrictamente de solo lectura** en `RF14` (solo modificables mediante `RF20`); `GET /api/v1/admin/business/profile` retorna además `maps_url`, `logo_url`, `hero_image_url` y `storage_enabled`. |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF07`, `RNF11`, `RNF15` |

#### RF15 — Emisión de Tarjeta de Sellos para Apple Wallet (`.pkpass`) (`v2.0`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF15` |
| **Nombre del Requerimiento** | Emisión de Tarjeta de Sellos para Apple Wallet (`.pkpass`) |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Cliente` autenticado generar y descargar en un toque un archivo `.pkpass` nativo de Apple Wallet (estilo `storeCard`) correspondiente a su tarjeta de sellos en un negocio específico donde esté inscrito, incluyendo su código QR personal al frente, su progreso de sellos, sus cupones activos en el reverso (`backFields`) y los metadatos de proximidad y actualización push. |
| **Entradas / Precondiciones** | Solicitud autenticada **`POST /api/v1/customer/wallet/apple/{business_id}`** (protegida por `csrfMiddleware` y `RateLimiter` por cliente/IP). Proveedor de Apple Wallet habilitado en la configuración del servidor (`APPLE_PASS_TYPE_ID`, `APPLE_TEAM_ID`, certificado/llave Pass Type ID, WWDR y `WALLET_TOKEN_SECRET`). El cliente debe estar inscrito en `business_customers(business_id, customer_id)` y el negocio debe tener `loyalty_programs` configurado. |
| **Resultados / Criterios de Aceptación** | (1) Se verifica primero membresía en `business_customers(business_id, customer_id)` (si no está inscrito o el negocio no existe → `404` uniforme anti-enumeración) y luego programa de lealtad (si falta → `404 LOYALTY_PROGRAM_NOT_CONFIGURED`). (2) Se crea o reutiliza de forma idempotente por `(business_id, customer_id, 'APPLE')` un registro de pase con `serial_number` **UUID v4 aleatorio (`crypto/rand`, ≥ 128 bits)** y `auth_token_salt` aleatorio (≥ 16 bytes); el `authenticationToken` se deriva en memoria mediante `HMAC-SHA256(WALLET_TOKEN_SECRET, "kupo:apple-pass:v1:" || serial_number || ":" || auth_token_salt)` en Base64URL (43 chars) sin persistirlo en texto claro en PostgreSQL. (3) El `.pkpass` generado en memoria es un ZIP plano válido que contiene `pass.json` (serializado estrictamente con `encoding/json.Marshal` sobre structs tipados), recursos PNG integrados (`icon.png`, `icon@2x.png`, `logo.png`, `logo@2x.png`), `manifest.json` (hashes SHA-1 de todos los archivos) y `signature` (firma PKCS#7/CMS desacoplada con certificado Pass Type ID + WWDR). (4) `pass.json` incluye: `barcodes` (`PKBarcodeFormatQR`) con `qr_token` opaco del cliente, progreso (`active_stamps / stamps_goal`), descripción de recompensa, contador de cupones activos y campo de alerta usando plantillas constantes del sistema en `changeMessage` (sin interpolar texto de usuario en la cadena de formato), `backFields` con los **hasta 10 cupones elegibles** (`status = 'ACTIVE' AND starts_at <= now AND expires_at > now AND used_count < max_uses AND (customer_id = $cust OR (customer_id IS NULL AND is_public = TRUE)) AND NOT EXISTS redención del cliente`) ordenados por `expires_at ASC`, `locations` con la ubicación principal y `relevantText` si existe (`RF14`), y `webServiceURL` + `authenticationToken`. (5) Responde `200 OK` con `Content-Type: application/vnd.apple.pkpass`. (6) Si Apple Wallet no está configurado retorna `503 WALLET_PROVIDER_UNAVAILABLE`. |
| **RNF Asociados** | `RNF01`, `RNF04`, `RNF05`, `RNF11`, `RNF12` |

#### RF16 — Emisión de Tarjeta de Sellos para Google Wallet (`Save to Google Wallet`) (`v2.0`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF16` |
| **Nombre del Requerimiento** | Emisión de Tarjeta de Sellos para Google Wallet (`Save to Google Wallet`) |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Cliente` autenticado generar en un toque un enlace oficial `Save to Google Wallet` para guardar su tarjeta de sellos de un negocio específico (`LoyaltyClass` + `LoyaltyObject`), mostrando su código QR personal, progreso de sellos, ubicación del negocio para geofencing y lista de cupones activos en los módulos de detalle/reverso del pase. |
| **Entradas / Precondiciones** | Solicitud autenticada **`POST /api/v1/customer/wallet/google/{business_id}`** (protegida por `csrfMiddleware` y `RateLimiter`). Proveedor de Google Wallet habilitado (`GOOGLE_WALLET_ISSUER_ID` y credenciales Service Account en memoria). Cliente inscrito en `business_customers(business_id, customer_id)` y programa de lealtad configurado. |
| **Resultados / Criterios de Aceptación** | (1) Verifica primero membresía (`404` uniforme si no pertenece o el negocio no existe) y programa de lealtad (`404 LOYALTY_PROGRAM_NOT_CONFIGURED`). (2) Crea o reutiliza de forma idempotente el registro del pase por `(business_id, customer_id, 'GOOGLE')` con `serial_number` UUID v4 opaco, usando identificadores aislados por entorno y tenant: `class_id = <ISSUER_ID>.kupo_<env>_biz_<business_id>` y `object_id = <ISSUER_ID>.kupo_<env>_pass_<serial_number>`. (3) Sincroniza vía REST API (`walletobjects/v1`, timeout ≤ 5 s) la `LoyaltyClass` del negocio (nombre, `programLogo` usando `logo_url` del negocio o fallback HTTPS `GOOGLE_WALLET_LOGO_URL` / default institucional, `heroImage` si existe `hero_image_url`, color de marca y ubicación principal si existe) y el `LoyaltyObject` del cliente (`barcode.type = QR_CODE` con `qr_token`, puntos primarios `active_stamps / stamps_goal`, **`secondaryLoyaltyPoints`** mostrando el número de cupones activos en el frente, recompensa y `textModulesData` con los **hasta 10 cupones elegibles** bajo el mismo predicado estricto y orden `expires_at ASC` de `RF15`, más **`linksModuleData`** incluyendo `<APP_BASE_URL>/app` únicamente si `APP_BASE_URL` usa `https://` —cero PII/tokens— y Google Maps (usando `EffectiveMapsURL()`: `maps_url` oficial del negocio si existe, o `https://www.google.com/maps/search/?api=1&query=<lat:.6f>,<lng:.6f>` si el negocio tiene coordenadas)). (4) Firma un **skinny JWT `RS256`** con la clave privada en memoria de la Service Account que incluye únicamente `{ "id": "<object_id>" }` en `payload.loyaltyObjects` (cero PII/`qr_token` en URL) y claims obligatorios `iss`, `aud="google"`, `typ="savetowallet"`, `iat` UTC y `origins` explícito derivado de `ALLOWED_ORIGINS`/`APP_BASE_URL` (prohibido vacío o `*` en producción). Retorna `200 OK` con `{ "save_url": "https://pay.google.com/gp/v/save/<jwt>" }`. (5) Si Google Wallet no está configurado retorna `503 WALLET_PROVIDER_UNAVAILABLE`. |
| **RNF Asociados** | `RNF01`, `RNF04`, `RNF05`, `RNF11`, `RNF12` |

#### RF17 — Servicio Web Apple PassKit y Registro de Dispositivos (`v2.0`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF17` |
| **Nombre del Requerimiento** | Servicio Web Apple PassKit y Registro de Dispositivos |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá implementar los cinco endpoints del protocolo oficial **Apple PassKit Web Service (`v1`)** bajo `/api/v1/wallet/apple/v1/...` para permitir que los dispositivos iOS registren sus tokens push APNs, consulten qué pases fueron modificados, descarguen la última versión firmada del `.pkpass`, se desregistren al eliminar el pase y envíen logs de diagnóstico. |
| **Entradas / Precondiciones** | Peticiones HTTP conformes a la especificación de Apple PassKit (exentas de `csrfMiddleware` y sin lectura de cookies, protegidas por `RateLimiter`); cabecera `Authorization: ApplePass <authenticationToken>` en los endpoints de registro, descarga y baja. |
| **Resultados / Criterios de Aceptación** | (1) En los 4 endpoints con `{passTypeID}`, valida `{passTypeID} == APPLE_PASS_TYPE_ID`. En los endpoints con `Authorization: ApplePass <token>`, deriva en memoria el token esperado del pase y lo compara con `hmac.Equal` (tiempo constante); si `passTypeID` no coincide, `serialNumber` no existe o el token es inválido/ausente, responde siempre **`401 Unauthorized` uniforme** (anti-enumeración). (2) `POST .../devices/{deviceID}/registrations/{passTypeID}/{serial}` valida formato de `deviceID` (`^[A-Za-z0-9_-]{1,128}$`) y `pushToken` (hexadecimal `32..256` chars), aplica límite máximo de **10 dispositivos activos por pase** (`409` si se excede con un `deviceID` nuevo) y registra `(deviceID, pushToken, serial)` de forma atómica e idempotente (`201 Created` si es nuevo, `200 OK` si ya existía actualizando `pushToken`). (3) `GET .../devices/{deviceID}/registrations/{passTypeID}` (con `passesUpdatedSince` opcional; retorna `400` si formato inválido) retorna `200 OK` con `{ "lastUpdated": "<rfc3339>", "serialNumbers": [...] }` o **`204 No Content` uniforme** si `passTypeID` no coincide, `deviceID` no existe o no hay pases modificados. (4) `GET .../passes/{passTypeID}/{serial}` regenera y firma el `.pkpass` actualizado retornando `200 OK` con `Last-Modified` (formato HTTP-date UTC), o `304 Not Modified` si `If-Modified-Since` ≥ `updated_at` truncado a segundos. (5) `DELETE .../devices/{deviceID}/registrations/{passTypeID}/{serial}` elimina el registro del dispositivo (`200 OK`). (6) `POST .../log` aplica `RateLimiter` dedicado (ej. 10 req/min por IP), `http.MaxBytesReader` ≤ **16 KiB**, máximo **20 entradas** en `logs[]`, trunca cada entrada a **≤ 512 bytes** eliminando caracteres de control, la registra en `log/slog` con atributo fijo `source=apple_passkit_client` y responde `200 OK`. |
| **RNF Asociados** | `RNF01`, `RNF02`, `RNF05`, `RNF12` |

#### RF18 — Actualización Push Automática de Pases ante Eventos del Dominio (`v2.0`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF18` |
| **Nombre del Requerimiento** | Actualización Push Automática de Pases ante Eventos del Dominio |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá mantener sincronizados los pases nativos activos en Apple Wallet y Google Wallet cada vez que cambie el estado relevante del cliente o del negocio, distinguiendo entre eventos de cliente (con notificación push cuando aporte valor) y eventos de negocio (actualización silenciosa con fan-out acotado). |
| **Entradas / Precondiciones** | Confirmación exitosa de una transacción de negocio: (a) **eventos de cliente**: `RF06` (sello otorgado y/o recompensa emitida), `RF09` (redención de cupón), `RF10` sobre cupón personal; (b) **eventos de negocio**: `RF05` (programa de lealtad), `RF07` únicamente cuando `is_public = true AND starts_at <= now`, `RF10` sobre cupón público, `RF14` (ubicación/marca), `RF20` (logo/hero del negocio). Cupones privados (`is_public = false, customer_id IS NULL`) o futuros (`starts_at > now`) no disparan actualizaciones. |
| **Resultados / Criterios de Aceptación** | (1) La actualización se despacha **después** del commit transaccional mediante un **dispatcher con worker pool y cola acotada** (ej. 5–10 workers, backpressure controlado y drenado acotado compatible con Cloud Run), de forma que un fallo o lentitud en APNs/Google API **nunca** revierta ni bloquee `RF05`/`RF06`/`RF07`/`RF09`/`RF10`/`RF14`/`RF20` (`RNF11`). (2) En Apple Wallet, para pases activos (≥ 1 dispositivo registrado), se actualiza `updated_at` (y el mensaje de último evento para `changeMessage` en eventos de cliente) y se envía push vacío APNs HTTP/2 con timeout acotado; si APNs responde `410 Unregistered`, el registro de dispositivo se elimina automáticamente. (3) En Google Wallet: (a) ante `RF14` o `RF20`, se actualiza únicamente `LoyaltyClass` (1 llamada); (b) ante cambios de sellos/programa/cupones (`RF05`, `RF06`, `RF07` público, `RF09`, `RF10`), se ejecuta `PATCH` silencioso del `LoyaltyObject`; (c) únicamente ante eventos de alto valor para el cliente (nuevo sello o recompensa ganada en `RF06`), se envía `addMessage` con `messageType: TEXT_AND_NOTIFY` tras verificar y reservar **atómicamente en PostgreSQL** (bajo `SELECT ... FOR UPDATE` sobre `wallet_passes`) la cuota compartida de **máximo 3 notificaciones push cada 24 horas por objeto**; si se alcanzó la cuota o Google devuelve `429`, se omite `addMessage` sin reintentos en bucle conservando el `PATCH` silencioso. |
| **RNF Asociados** | `RNF02`, `RNF06`, `RNF11`, `RNF12` |

#### RF19 — Notificación Push Nativa de Cupones Próximos a Vencer (`v2.0`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF19` |
| **Nombre del Requerimiento** | Notificación Push Nativa de Cupones Próximos a Vencer |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá enviar una notificación push nativa en Apple Wallet y Google Wallet a los clientes con pase Wallet activo cuando tengan uno o más cupones elegibles próximos a expirar dentro de la ventana configurada (por defecto **24 horas** antes de `expires_at` UTC), garantizando semántica *at-most-once* e idempotencia mediante un endpoint interno protegido invocable por Cloud Scheduler/cron en lotes acotados. |
| **Entradas / Precondiciones** | Petición `POST /api/v1/internal/jobs/expiring-coupons` (exenta de `csrfMiddleware`, rechaza peticiones con cabeceras de navegador `Origin` o `Sec-Fetch-Site` con `403`, protegida por `RateLimiter` dedicado de 10 req/min y `MaxBytesReader` ≤ 4 KiB) con cabecera `X-Internal-Job-Secret` (prohibido por query param). Ventana configurable vía `WALLET_EXPIRY_ALERT_WINDOW` (default `24h`, rango `1h..168h`). Opcionalmente `batch_size` (default `100`, máximo `500`) para garantizar ejecución compatible con `WriteTimeout`. |
| **Resultados / Criterios de Aceptación** | (1) Si `INTERNAL_JOB_SECRET` no está configurado, retorna `503 Service Unavailable` (fail-closed); si el secreto no coincide (comparación constante de `sha256.Sum256` sin fuga de longitud), retorna `401 Unauthorized`. (2) Selecciona hasta `batch_size` pares `(wallet_pass, coupon)` pendientes donde el pase esté **activo** (Apple con ≥ 1 dispositivo registrado o Google emitido) y el cupón cumpla estrictamente: `c.business_id = wp.business_id AND c.status = 'ACTIVE' AND c.starts_at <= now AND c.expires_at > now AND c.expires_at <= now + window AND c.used_count < c.max_uses AND (c.customer_id = wp.customer_id OR (c.customer_id IS NULL AND c.is_public = TRUE)) AND NOT EXISTS redención previa del cliente`. (3) Para cada candidato: (a) en Google Wallet verifica y reserva atómicamente primero la cuota compartida de 3 push/24h (`RF18` + `RF19`); si no hay cuota, incrementa `skipped_quota` **sin** insertar registro de envío para permitir reevaluación posterior; (b) inserta de forma atómica (`INSERT ... ON CONFLICT DO NOTHING` sobre `UNIQUE(wallet_pass_id, coupon_id, notification_type)`) en estado `PENDING` — si ya existía, incrementa `skipped_duplicate` y omite envío; (c) ejecuta el push con worker pool acotado (5–10 workers, timeout ≤ 5 s por llamada y presupuesto global compatible con `WriteTimeout`) actualizando el estado a `SENT` o `FAILED` (semántica *at-most-once*). (4) Retorna `200 OK` con únicamente contadores agregados (cero PII): `{ "evaluated": N, "notified": M, "skipped_duplicate": K, "skipped_quota": Q, "failed": F }`. |
| **RNF Asociados** | `RNF02`, `RNF05`, `RNF06`, `RNF07`, `RNF11`, `RNF12` |

#### RF20 — Carga, Optimización y Eliminación de Imágenes de Marca del Negocio (`v2.1`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF20` |
| **Nombre del Requerimiento** | Carga, Optimización y Eliminación de Imágenes de Marca del Negocio (`logo` y `hero`) |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` subir (`POST /api/v1/admin/business/assets/{kind}`) o eliminar (`DELETE /api/v1/admin/business/assets/{kind}`) el logo cuadrado (`logo`) y el banner inferior (`hero`) de su negocio para personalizar las tarjetas Google Wallet (`RF16`) y la vista web (`RF11`), optimizando automáticamente peso/dimensiones y aplicando caché inmutable para minimizar costos de almacenamiento y lecturas del bucket S3/Cloudflare R2. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado (ruta **protegida por `csrfMiddleware`** validando `Origin`/`Sec-Fetch-Site` y aceptando `multipart/form-data` únicamente aquí, más `assetRL` dedicado de **10 req/min** por IP). `{kind}` ∈ `{"logo", "hero"}` (otro valor → `422`). Campo multipart `file` leído **100% en memoria** vía `r.MultipartReader()` (cero temporales en disco) con límite `http.MaxBytesReader` ≤ `2 MiB + 64 KiB` y archivo `file` ≤ **2 MiB** exactos (`413 PAYLOAD_TOO_LARGE` si excede). Almacenamiento S3/R2 configurado (`S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_PUBLIC_BASE_URL`). |
| **Resultados / Criterios de Aceptación** | (1) Si S3/R2 no está configurado, `POST` retorna `503 STORAGE_UNAVAILABLE`. (2) Antes de decodificar píxeles, valida cabecera (`image.DecodeConfig`) aceptando exclusivamente `image/jpeg` o `image/png` por *magic bytes* (`422` para SVG/GIF/otros) y dimensiones `width > 0 && height > 0 && width <= 4096 && height <= 4096 && int64(width)*int64(height) <= 16_000_000` (`422` si excede), bajo un semáforo de concurrencia de **máx. 2 procesamientos simultáneos** anti-OOM. (3) Re-codifica desde píxeles (eliminando 100% de EXIF/metadatos): `logo` se recorta centrado a 1:1 **sin upscaling** (escala hacia abajo bilineal solo si supera `660×660` px; PNG `BestCompression` si tiene transparencia alfa real, JPEG calidad 82 si es opaca); `hero` se recorta centrado a relación 3.07:1 (máx. `1032×336` px), componiendo transparencia alfa sobre fondo sólido (`brand_color` o blanco) antes de codificar a JPEG calidad 80. (4) Genera clave inmutable `businesses/<business_id>/<kind>-<sha256_12>.<ext>` y ejecuta en orden seguro: (a) sube vía S3 SigV4 (`Cache-Control: public, max-age=31536000, immutable`, `x-amz-content-sha256` completo) solo si `newKey != oldKey`, (b) persiste `newURL`/`newKey` en PostgreSQL, (c) borra best-effort `oldKey` únicamente si `oldKey != "" && oldKey != newKey && strings.HasPrefix(oldKey, "businesses/"+businessID+"/")`, (d) dispara sincronización `LoyaltyClass` (`RF18`). Responde `200 OK` con el perfil actualizado. (5) `DELETE /api/v1/admin/business/assets/{kind}` limpia los campos en PostgreSQL, borra best-effort el objeto anterior validando prefijo multi-tenant, dispara `RF18` y responde `200 OK`. |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF11`, `RNF13` |

#### RF21 — Redirección Automática de Sesión Activa y Continuidad de Sesión (`v2.2`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF21` |
| **Nombre del Requerimiento** | Redirección Automática de Sesión Activa y Continuidad de Sesión |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá redirigir automáticamente hacia el panel interno correspondiente a su rol a toda persona que cuente con una sesión activa (o renovable mediante `refresh_token` vigente) e intente navegar a la raíz (`/`), `/login`, registro, recuperación de contraseña o rutas fuera de la aplicación, evitando confusión y re-autenticaciones innecesarias. |
| **Entradas / Precondiciones** | Navegación en el cliente web (React Router) hacia `/`, `/login`, `/register/business`, `/register/customer`, `/forgot-password`, `/reset-password` o cualquier ruta comodín `*`. Estado de autenticación resuelto por `AuthContext` vía `GET /api/v1/auth/me`. |
| **Resultados / Criterios de Aceptación** | (1) **Continuidad de sesión (`refresh_token`):** al consultar `GET /api/v1/auth/me` en el arranque de la app, si responde `401` (por expiración del `access_token` de 15 min), el cliente HTTP (`web/src/lib/api.ts`) deberá intentar automáticamente una única renovación mediante `POST /api/v1/auth/refresh` y reintentar `GET /api/v1/auth/me` antes de considerar al usuario sin sesión (excluyendo del auto-refresh los endpoints de login, refresh, logout, forgot-password y reset-password). (2) **Redirección automática por rol (`replace`):** si existe sesión activa, toda visita a `/`, `/login`, `/register/business`, `/register/customer`, `/forgot-password` o ruta inexistente (`*`) redirige inmediatamente con `replace` a `/admin` (`ADMIN`), `/reception` (`RECEPTION`) o `/app` (`CUSTOMER`). (3) **Caso borde `/reset-password`:** si la URL contiene un parámetro `token` no vacío (`?token=...`), permite abrir la pantalla de restablecimiento aun cuando exista otra sesión activa en el navegador (soporte a dispositivos compartidos); si no contiene `token` y hay sesión activa, redirige al home del rol. (4) **Sin parpadeo (*no flash*):** mientras `AuthContext` está en estado `loading` inicial, las rutas protegidas y de invitado muestran un indicador neutro de carga sin renderizar el formulario de login ni provocar saltos de layout. (5) **Cierre de sesión limpio:** al pulsar **Salir** (`logout`), se limpia el estado de sesión y las cookies y se navega a `/` (landing pública) sin rebotar de vuelta al panel. |
| **RNF Asociados** | `RNF04`, `RNF05`, `RNF09`, `RNF14` |

#### RF22 — Botón de Acceso Directo / Instalación PWA desde el Home de cada Rol (`v2.2`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF22` |
| **Nombre del Requerimiento** | Botón de Acceso Directo / Instalación PWA desde el Home de cada Rol |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá ofrecer un botón visible en el home de cada rol autenticado (`Cliente` en `/app`, `Recepción` en `/reception` y `Administrador` en `/admin`) para crear un acceso directo / instalar Kupo en el dispositivo apuntando a `/login` en modo `standalone`, ofreciendo experiencia de aplicación instalada sin que el usuario tenga que recordar la URL. |
| **Entradas / Precondiciones** | Usuario autenticado ubicado en el home de su rol (`/app`, `/reception` o `/admin`). Aplicación servida sobre HTTPS (o `localhost` en desarrollo) con manifiesto Web App (`site.webmanifest`), íconos PNG y Service Worker (`sw.js`) registrados. |
| **Resultados / Criterios de Aceptación** | (1) **Manifiesto e íconos instalables:** `web/public/site.webmanifest` define `start_url: "/login"`, `scope: "/"`, `display: "standalone"`, `name`, `short_name: "Kupo"`, `theme_color`, `background_color` e íconos PNG válidos de `192×192` (`any`) y `512×512` (`any` y `maskable`), además de `<link rel="apple-touch-icon">` (`180×180` PNG) y meta tags `apple-mobile-web-app-capable` / `apple-mobile-web-app-title` en `web/index.html`. (2) **Presencia en los 3 roles:** el botón (≥ `48px` de altura táctil en móvil, etiqueta clara como *"Instalar app"* o *"Acceso directo"*) se muestra en la vista principal de **Cliente** (`/app` sección `home`), **Recepción** (`/reception`, cabecera principal) y **Administrador** (`/admin`, cabecera principal). (3) **Ocultamiento automático en modo instalado:** si la aplicación ya se está ejecutando en modo instalado (`window.matchMedia('(display-mode: standalone)').matches` o `navigator.standalone === true`), o tras completarse el evento `appinstalled`, el botón se oculta automáticamente. (4) **Instalación nativa en 1 toque (Chromium):** cuando el navegador haya emitido `beforeinstallprompt`, pulsar el botón invoca `prompt()` directamente, muestra estado de carga mientras espera `userChoice` y ofrece confirmación visual si fue instalada o estado limpio si el usuario canceló. (5) **Guía multiplataforma + respaldo universal (iOS Safari, Firefox, WebViews y navegadores sin `beforeinstallprompt`):** pulsar el botón abre un modal accesible (cerrable con `Esc`, botón cerrar y clic en backdrop) con instrucciones visuales breves adaptadas a la plataforma detectada (en iOS Safari: *Compartir → Agregar a pantalla de inicio*; en otros navegadores: menú del navegador → *Agregar a pantalla de inicio / Instalar*) y un botón funcional **"Copiar enlace de acceso"** que copia `<origin>/login` al portapapeles con confirmación visual (y fallback si el portapapeles no está disponible). (6) **Sinergia con `RF21`:** al abrir el acceso directo (`/login`), si el usuario conserva sesión vigente entra directamente a su panel; si cerró sesión o expiró, cae directo en el formulario de inicio de sesión. |
| **RNF Asociados** | `RNF05`, `RNF09`, `RNF14` |

#### RF23 — Selector Interactivo de Ubicación, Resolución de Enlaces de Google Maps y Dirección Visible para Clientes (`v2.3`)

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF23` |
| **Nombre del Requerimiento** | Selector Interactivo de Ubicación, Resolución de Enlaces de Google Maps y Dirección Visible para Clientes |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá facilitar al `Administrador` la captura visual de la ubicación de su negocio mediante pegado/resolución automática de enlaces de Google Maps (`maps_url` largos o cortos `maps.app.goo.gl`), búsqueda de dirección y mapa interactivo con pin arrastrable (arquitectónicamente desacoplado con Leaflet/OpenStreetMap por defecto y preparado para enchufar Google Maps Platform a futuro), y mostrar al `Cliente` en **Mis Sellos** la dirección legible del negocio junto con un botón directo **"Cómo llegar"** a Google Maps. |
| **Entradas / Precondiciones** | **Backend:** Endpoint autenticado `POST /api/v1/admin/business/location/resolve-maps-url` (rol `ADMIN`, protegido por `csrfMiddleware`, `RateLimiter` dedicado ≤ 15 req/min y `MaxBytesReader` ≤ 4 KiB) recibiendo `{ "url": "<enlace Google Maps>" }` (≤ 2048 runes para soportar URLs largas de escritorio). **Frontend Admin:** Pestaña *Ubicación y Wallet* con componente `<LocationMapPicker>` cargado bajo `React.lazy()`. **Frontend Cliente:** Sección *Mis Sellos* (`/app/stamps`). |
| **Resultados / Criterios de Aceptación** | (1) **Resolución de enlaces Google Maps (largos y cortos):** al enviar un enlace válido de Google Maps (`https://www.google.com/maps/...`, `https://maps.google.com/...`, `https://maps.app.goo.gl/...`, `https://goo.gl/maps/...`), el backend valida la URL con la allowlist de dominio, extrae coordenadas WGS 84 directamente si están en la URL o sigue redirecciones seguras (`RNF15`, máx. 3 saltos solo dentro de hosts oficiales de Google Maps, bloqueo de IPs privadas/metadata, timeout ≤ 5 s) para extraer `latitude`, `longitude`, `maps_url` canónica (≤ 500 chars, validada contra allowlist) y opcionalmente `suggested_address`/`place_name`, retornando `200 OK`. (2) **Errores claros de resolución:** URLs fuera de la allowlist de Google Maps o con esquema distinto de `https://` retornan `422 INVALID_MAPS_URL`; enlaces de Google Maps válidos sin coordenadas extraíbles retornan `422 MAPS_URL_UNRESOLVABLE` con mensaje accionable (*"Pega el enlace de un punto o ficha específica en Google Maps, o ajusta el pin en el mapa"*); fallos de red/timeout contra Google retornan `502` o degradan limpiamente sin afectar el guardado manual. (3) **Selector visual desacoplado en Admin (sin captura manual de latitud/longitud):** el Administrador puede seleccionar ubicación desde dos pestañas limpias: (a) *Buscar en el mapa* (buscador de dirección con debounce ≥ 600 ms, botón *Mi ubicación* GPS y mapa interactivo Leaflet/OSM con pin arrastrable y atribución oficial `© OpenStreetMap contributors`), o (b) *Enlace Google Maps* (pegar link y pulsar *Extraer ubicación*), acompañado del campo **Dirección visible del local** (con autocompletado desde el pin) y **vista previa en vivo** de la tarjeta en **Mis Sellos**. El proveedor de mapa/búsqueda se encapsula tras interfaces desacopladas (`LocationSearchProvider` / `LocationMapPickerProps`) para habilitar Google Maps Platform a futuro sin reescribir `AdminPage`. (4) **Dirección y "Cómo llegar" en Mis Sellos (`Cliente`):** en cada tarjeta de negocio de **Mis Sellos** (`/app/stamps`), si el negocio tiene `address`, se muestra con ícono de pin; si tiene `maps_url` (o coordenadas que producen `EffectiveMapsURL()`), se muestra el botón/enlace accesible **"Cómo llegar"** (`target="_blank" rel="noopener noreferrer"`, validado estrictamente en `https://` de Google Maps) que abre la ficha del local o las indicaciones en Google Maps. |
| **RNF Asociados** | `RNF01`, `RNF04`, `RNF05`, `RNF09`, `RNF11`, `RNF15` |

---

### 3.3 Requerimientos No Funcionales

#### 3.3.1 Rendimiento / Desempeño
- **`RNF01` — Tiempo de respuesta:** El 95% (p95) de las solicitudes a los endpoints de la API REST (validación, redención, registro de sellos, consultas paginadas y generación de `.pkpass`) deberá responder en **menos de 300 ms** bajo carga normal de operación (excluyendo latencia de llamadas síncronas externas a Google Wallet API o SMTP, las cuales operarán con timeout máximo estricto de 5 s).
- **`RNF02` — Concurrencia y atomicidad:** El sistema deberá soportar múltiples operaciones simultáneas en recepción, registro de dispositivos PassKit, reserva de cuota push de Google Wallet (3/24h) y ejecuciones concurrentes de jobs sin condiciones de carrera (*race conditions* / TOCTOU). Toda actualización de `used_count`, conteo de sellos, registro de dispositivos, cuota push e idempotencia de notificaciones deberá ejecutarse de forma atómica en PostgreSQL y validarse mediante pruebas concurrentes con `go test -race`.

#### 3.3.2 Seguridad
- **`RNF03` — Autenticación y resguardo de credenciales:** Las contraseñas deberán almacenarse únicamente mediante funciones de hash criptográfico resistentes a fuerza bruta (**Argon2id** con semáforo anti-DoS y longitud acotada `8..128` bytes). Nunca se registrarán contraseñas, tokens de sesión, tokens de recuperación, `authenticationToken` de PassKit ni claves privadas en logs (`log/slog`) ni respuestas HTTP. El fallback `LogSender` de recuperación de contraseña queda estrictamente limitado a `ENV=development` y **prohibido** en `ENV=production`.
- **`RNF04` — Control de acceso (RBAC) y aislamiento multi-negocio:** Cada operación protegida deberá verificar el rol (`Administrador`, `Recepción`, `Cliente`) y filtrar obligatoriamente por `business_id` o `customer_id` extraídos de las credenciales verificadas en el backend. Un cliente solo podrá generar pases de negocios en los que esté inscrito (`business_customers`), respondiendo `404` uniforme si no existe inscripción o negocio.
- **`RNF05` — Seguridad web y de datos:** Comunicación obligatoria sobre HTTPS/TLS en producción; consultas SQL 100% parametrizadas; límites de tamaño de cuerpo (`http.MaxBytesReader`, con límites reducidos en `/log` ≤ 16 KiB y `/internal/jobs/*` ≤ 4 KiB); timeouts explícitos en `http.Server`; CSRF fail-closed en rutas de navegador (exención estricta solo en `/api/v1/wallet/apple/v1/` y `/api/v1/internal/jobs/` sin lectura de cookies); y `RateLimiter` acotado anti-OOM aplicado a auth, recepción, admin mutable, PassKit y jobs internos, con soporte configurable `TRUST_PROXY` para extracción segura de IP cliente detrás de Cloud Run / Cloudflare (nunca confiando ciegamente en `X-Forwarded-For` falsificable).
- **`RNF12` — Seguridad criptográfica de pases y endpoints internos:**
  - Los certificados y claves privadas (Apple Pass Type ID, WWDR, APNs y Google Cloud Service Account) se cargarán exclusivamente desde variables de entorno/Secret Manager **100% en memoria** (cero archivos temporales en disco, nunca commiteados). La Service Account de Google no tendrá roles IAM de proyecto GCP (solo acceso en Google Pay & Wallet Console, scope `wallet_object.issuer`).
  - `WALLET_TOKEN_SECRET` (≥ 32 bytes, distinto de `JWT_SECRET`) deriva el `authenticationToken` de cada pase Apple mediante `HMAC-SHA256` + `auth_token_salt` por pase, validado con `hmac.Equal` (cero tokens en texto claro en PostgreSQL).
  - Excepción criptográfica acotada: SHA-1 se permite **exclusivamente** para generar `manifest.json` dentro de `.pkpass` por exigencia oficial del formato Apple PassKit, construyendo el ZIP en memoria únicamente con nombres de archivo planos y fijos (prevención total de Zip Slip).
  - Las llamadas salientes a APNs y Google Wallet API usarán TLS ≥ 1.2 contra hosts oficiales fijos (base URL inyectable únicamente en tests para prevenir SSRF).
  - `INTERNAL_JOB_SECRET` (≥ 32 bytes exigido si está configurado en `ENV=production`) se comparará mediante `subtle.ConstantTimeCompare` sobre `sha256.Sum256` (sin fuga de longitud), recomendando adicionalmente Cloud Run IAM / OIDC en producción.

#### 3.3.3 Fiabilidad y Disponibilidad
- **`RNF06` — Disponibilidad y observabilidad:** El sistema tendrá una disponibilidad objetivo del **99.5%**, exponiendo endpoints de salud (`GET /healthz`, `GET /health`), versión (`GET /version`), logs estructurados en JSON (`log/slog`) y apagado ordenado (*graceful shutdown*) ante señales del sistema operativo (incluyendo drenado acotado de notificaciones push pendientes).
- **`RNF07` — Integridad financiera, temporal e idempotencia:** Todos los montos monetarios se procesarán en unidades enteras mínimas (`int64`, centavos) con piso en `0`; todas las marcas temporales se almacenarán y compararán en **UTC**; y las operaciones de redención, sellos y alertas de vencimiento soportarán idempotencia persistida en PostgreSQL.
- **`RNF11` — Resiliencia y degradación limpia de integraciones externas:** Un error, timeout o ausencia de configuración en SMTP, Apple Wallet/APNs, Google Wallet API o Object Storage S3/R2 jamás podrá impedir el arranque del servidor ni revertir una operación crítica de negocio (registro de sellos, creación/revocación de cupones o actualización de perfil). Toda llamada saliente HTTP/APNs/SMTP/S3 deberá contar con `context.WithTimeout` estricto (≤ 5–10 s), concurrencia acotada (worker pool anti-OOM) y manejo explícito de errores.
- **`RNF13` — Seguridad y economía de almacenamiento de medios (Object Storage S3/R2):**
  - El procesamiento de imágenes (`RF20`) opera 100% en memoria (`r.MultipartReader()`, cero temporales en disco) bajo semáforo anti-OOM (máx. 2 concurrentes) y `assetRL` (10 req/min), validando `DecodeConfig` (`≤ 4096×4096`, `int64(w)*int64(h) ≤ 16_000_000`), *magic bytes* solo `image/jpeg`/`image/png` (sin SVG), re-encoding completo anti-EXIF/polyglot y claves generadas por el servidor (`businesses/<uuid>/<kind>-<sha256_12>.<ext>`).
  - `S3_BUCKET` se valida con patrón DNS-safe (`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`). En `ENV=production`, `S3_ENDPOINT` y `S3_PUBLIC_BASE_URL` exigen `https://` sin credenciales/query/fragment/`*`, y `S3_ENDPOINT` rechaza hosts loopback/link-local/metadata (`localhost`, `127.0.0.0/8`, `::1`, `169.254.0.0/16`, `metadata.google.internal`).
  - El cliente S3 SigV4 (Go stdlib puro, 0 nuevas dependencias externas en `go.mod`) usa `TLS >= 1.2`, deshabilita redirecciones automáticas (`CheckRedirect` → `http.ErrUseLastResponse`) para evitar fuga de firmas `Authorization`, y firma el payload completo con `x-amz-content-sha256`.
  - Todo objeto público se sube con `Cache-Control: public, max-age=31536000, immutable` y elimina best-effort el objeto previo validando prefijo multi-tenant (`businesses/<business_id>/`). En frontend, `<img src>` de logos/heroes usa `referrerPolicy="no-referrer"`.
- **`RNF14` — Seguridad, Privacidad y Aislamiento de PWA / Service Worker (`v2.2`):**
  - El Service Worker (`web/public/sw.js`) **jamás** deberá almacenar en Cache Storage respuestas de `/api/*`, cookies, tokens, datos personales de clientes ni vistas autenticadas, previniendo fugas de información entre sesiones en dispositivos compartidos (tablets/PCs de recepción).
  - El Service Worker operará como *pass-through* de red seguro para peticiones dinámicas y se actualizará de forma no intrusiva (`skipWaiting` / `clients.claim` únicamente sin romper sesiones activas), sirviéndose con `Cache-Control: no-cache` en `web/public/_headers` para garantizar actualizaciones inmediatas en Cloudflare Pages.
  - Los componentes de instalación PWA (`RF22`) cumplirán accesibilidad **WCAG AA** (contraste ≥ 4.5:1, botones táctiles ≥ `48px`, `role="dialog"`, `aria-modal="true"`, cierre por `Escape`, foco visible) y contemplarán los 4 estados de UI (idle/listo, loading/instalando, error/fallback portapapeles y success/instalado).
- **`RNF15` — Seguridad Anti-SSRF en Resolución de Enlaces de Mapas y Desacoplamiento de Proveedor (`v2.3`):**
  - La validación de `maps_url` en dominio (`internal/domain/vo` / `internal/domain/business`) exigirá esquema `https://` normalizado a minúsculas sin credenciales embebidas, puertos arbitrarios, backslash `\` ni punto final de host, longitud ≤ 500 runes para el enlace canónico persistido (`vo.MapsURL`) y ≤ 2048 runes para resolución (`vo.ResolvableMapsURL`), cero caracteres de control/BiDi y host+ruta estrictos de Google Maps (`maps.app.goo.gl`, `goo.gl` con `/maps/`, `maps.google.<tld>` con `""|"/"|"/maps"|"/maps/"` o `(www.)?google.<tld>` con `"/maps"|"/maps/"`).
  - El adaptador HTTP de resolución (`POST /api/v1/admin/business/location/resolve-maps-url`, Go stdlib puro, **0 nuevas dependencias en `go.mod`**) aplicará protección **anti-SSRF en profundidad**: `Proxy: nil`, `CheckRedirect` con `http.ErrUseLastResponse` y bucle explícito de máximo 3 saltos validando cada destino contra la allowlist (desenvolviendo `https://consent.google.com?continue=...` sin emitir petición HTTP y cortocircuitando apenas el `Location` traiga coordenadas), `DialContext` exigiendo puerto `443` + `addr.Unmap()` + rechazo de toda IP no global pública (loopback, RFC1918, `0.0.0.0/8`, link-local/metadata `169.254/16` y `fe80::/10`, CGNAT `100.64/10`, ULA `fc00::/7`, NAT64 `64:ff9b::/96` y `64:ff9b:1::/48`, documentación/benchmark/reservadas y multicast), `TLS >= 1.2`, timeout estricto ≤ 5 s y lectura de cuerpo acotada (≤ 64 KiB únicamente si las coordenadas no venían en la URL/Location).
  - En frontend (`web/`), el mapa interactivo (`leaflet`) se cargará de forma diferida (`React.lazy()`) únicamente al entrar a *Ubicación y Wallet* para no penalizar el tiempo de carga del Portal del Cliente ni de Recepción, y toda interacción con mapas/geocodificación operará tras interfaces desacopladas (`LocationSearchProvider` / `LocationMapAdapter`) preparadas para intercambiar OSM por Google Maps Platform mediante configuración sin cambios de backend.
  - Todo enlace externo `maps_url` renderizado en el Portal del Cliente se re-validará en cliente (esquema `https:` + host oficial de Google Maps) y se abrirá con `target="_blank" rel="noopener noreferrer"`.

#### 3.3.4 Mantenibilidad
- **`RNF08` — Arquitectura, calidad y pruebas:** El backend deberá respetar estrictamente las fronteras de **Clean Architecture** (`infrastructure → application → domain`), pasar `gofmt -s`, `golangci-lint run`, `govulncheck ./...` y `go test -race -cover ./...` en GitHub Actions, con cobertura objetivo **≥ 90%** en `internal/domain/**` y **≥ 85%** en `internal/application/**`. Toda dependencia externa añadida (p. ej. firma CMS/PKCS#7) deberá ser mínima, auditada y libre de CVEs, prefiriendo la librería estándar de Go siempre que sea viable. Los adaptadores de Apple Wallet (firma PKCS#7, ZIP `.pkpass`, PassKit Web Service, APNs) y Google Wallet (skinny JWT RS256, REST API) deberán verificarse integralmente en CI mediante certificados efímeros autogenerados en memoria y servidores `httptest`.

#### 3.3.5 Portabilidad
- **`RNF09` — Compatibilidad Web Responsive:** El frontend deberá adaptarse correctamente a pantallas móviles (desde 360px de ancho), tablets y escritorio en navegadores modernos (Chrome, Firefox, Edge, Safari).
- **`RNF10` — Portabilidad de despliegue:** El backend compilado en Go y el esquema de migraciones `goose` de PostgreSQL deberán poder ejecutarse indistintamente en entornos Linux, Windows, contenedores Docker distroless o Google Cloud Run mediante configuración por variables de entorno.

---

## 4. Apéndices

### Apéndice A — Matriz de Trazabilidad (RF ↔ Roles ↔ RNF)

> **Nota transversal:** `RNF08` (arquitectura, calidad y pruebas) y `RNF10` (portabilidad de despliegue) aplican transversalmente a todos los requerimientos `RF01`–`RF23`.

| RF | Nombre | Versión | Roles Autorizados | RNF Asociados |
| :--- | :--- | :--- | :--- | :--- |
| `RF01` | Registro de Negocio y Administrador | v1.0 / v1.1 | Público (crea Administrador) | `RNF01`, `RNF03`, `RNF04`, `RNF05` |
| `RF02` | Autenticación y Cierre de Sesión | v1.0 / v1.1 | Administrador, Recepción, Cliente | `RNF01`, `RNF03`, `RNF04`, `RNF05` |
| `RF03` | Gestión de Cuentas de Recepción | v1.0 / v1.1 | Administrador | `RNF03`, `RNF04`, `RNF05` |
| `RF04` | Registro e Identificación de Clientes | v1.0 / v1.1 | Público (Cliente), Recepción | `RNF01`, `RNF03`, `RNF05` |
| `RF05` | Configuración de Programa de Sellos | v1.0 / v1.1 | Administrador | `RNF04`, `RNF05`, `RNF07`, `RNF11` |
| `RF06` | Registro de Visita / Sello y Recompensa | v1.0 / v1.1 | Recepción | `RNF01`, `RNF02`, `RNF04`, `RNF07`, `RNF11` |
| `RF07` | Creación de Cupones Configurables | v1.0 / v1.1 | Administrador | `RNF04`, `RNF05`, `RNF07`, `RNF11` |
| `RF08` | Validación / Preview de Cupón | v1.0 / v1.1 | Recepción, Cliente | `RNF01`, `RNF04`, `RNF07` |
| `RF09` | Redención Confirmada por Recepción | v1.0 / v1.1 | Recepción | `RNF01`, `RNF02`, `RNF04`, `RNF05`, `RNF07`, `RNF11` |
| `RF10` | Revocación de Cupones | v1.0 / v1.1 | Administrador | `RNF04`, `RNF05`, `RNF07`, `RNF11` |
| `RF11` | Consulta de QR, Sellos y Cupones | v1.0 / v1.1 / v2.1 / v2.3 | Cliente | `RNF01`, `RNF04`, `RNF09`, `RNF15` |
| `RF12` | Historial y Resumen del Negocio | v1.0 / v1.1 | Administrador | `RNF01`, `RNF04` |
| `RF13` | Recuperación de Contraseña por Correo | v1.2 | Público (Administrador, Recepción activa, Cliente) | `RNF01`, `RNF03`, `RNF05`, `RNF11` |
| `RF14` | Configuración de Ubicación Principal y Marca del Pase | v2.0 / v2.3 | Administrador | `RNF04`, `RNF05`, `RNF07`, `RNF11`, `RNF15` |
| `RF15` | Emisión de Tarjeta de Sellos Apple Wallet (`.pkpass`) | v2.0 | Cliente | `RNF01`, `RNF04`, `RNF05`, `RNF11`, `RNF12` |
| `RF16` | Emisión de Tarjeta de Sellos Google Wallet (`Save JWT`) | v2.0 / v2.1 / v2.3 | Cliente | `RNF01`, `RNF04`, `RNF05`, `RNF11`, `RNF12` |
| `RF17` | Servicio Web Apple PassKit y Registro de Dispositivos | v2.0 | Sistema Apple Wallet (`ApplePass` auth) | `RNF01`, `RNF02`, `RNF05`, `RNF12` |
| `RF18` | Actualización Push Automática de Pases ante Eventos | v2.0 / v2.1 | Sistema (disparado por `RF05`, `RF06`, `RF07`, `RF09`, `RF10`, `RF14`, `RF20`) | `RNF02`, `RNF06`, `RNF11`, `RNF12` |
| `RF19` | Notificación Push Nativa de Cupones Próximos a Vencer | v2.0 | Planificador Externo (`X-Internal-Job-Secret`) | `RNF02`, `RNF05`, `RNF06`, `RNF07`, `RNF11`, `RNF12` |
| `RF20` | Carga, Optimización y Eliminación de Imágenes de Marca (`logo`/`hero`) | v2.1 | Administrador | `RNF04`, `RNF05`, `RNF11`, `RNF13` |
| `RF21` | Redirección Automática de Sesión Activa y Continuidad de Sesión | v2.2 | Administrador, Recepción, Cliente | `RNF04`, `RNF05`, `RNF09`, `RNF14` |
| `RF22` | Botón de Acceso Directo / Instalación PWA desde el Home de cada Rol | v2.2 | Administrador, Recepción, Cliente | `RNF05`, `RNF09`, `RNF14` |
| `RF23` | Selector Interactivo de Ubicación, Resolución de Enlaces Maps y Dirección en Mis Sellos | v2.3 | Administrador, Cliente | `RNF01`, `RNF04`, `RNF05`, `RNF09`, `RNF11`, `RNF15` |

### Apéndice B — Catálogo de Errores por Capa

#### Errores de Dominio (`internal/domain/**`)
- **Value Objects (`domain/vo`):** `ErrInvalidCurrency`, `ErrNegativeMoney`, `ErrInvalidPhone`, `ErrInvalidCoordinates`, `ErrInvalidBrandColor`, `ErrInvalidMapsURL`.
- **Cupones y Descuentos (`domain/coupon`):** `ErrCouponNotFound`, `ErrCouponCodeAlreadyExists`, `ErrInvalidCouponCode`, `ErrInvalidDiscount`, `ErrInvalidDateRange`, `ErrInvalidMaxUses`, `ErrCouponExpired`, `ErrCouponNotStarted`, `ErrCouponRevoked`, `ErrCouponExhausted`, `ErrCouponAlreadyRedeemedByUser`, `ErrCouponNotOwnedByCustomer`, `ErrCurrencyMismatch`, `ErrMinOrderNotMet`, `ErrInvalidOrderAmount`.
- **Negocios, Ubicación y Marca (`domain/business`):** `ErrBusinessNotFound`, `ErrInvalidBusinessID`, `ErrInvalidBusinessName`, `ErrInvalidTimezone`, `ErrInvalidAddress`, `ErrInvalidRelevantText`, `ErrInvalidAssetKind`.
- **Clientes y Lealtad (`domain/customer`, `domain/loyalty`):** `ErrCustomerNotFound`, `ErrPhoneAlreadyExists`, `ErrInvalidCustomerData`, `ErrInvalidQRToken`, `ErrInvalidEmail`, `ErrLoyaltyProgramNotConfigured`, `ErrInvalidStampsGoal`, `ErrInvalidRewardConfig`, `ErrInvalidStampExpiration`, `ErrInvalidDailyLimit`, `ErrStampDailyLimitReached`.
- **Autenticación (`domain/auth`):** `ErrUnauthorized`, `ErrForbidden`, `ErrStaffInactive`, `ErrInvalidRole`, `ErrInvalidEmail`, `ErrInvalidStaffData`.
- **Billeteras Digitales (`domain/wallet`):** `ErrInvalidWalletPlatform`, `ErrInvalidDeviceID`, `ErrInvalidPushToken`, `ErrWalletDeviceLimitReached`, `ErrWalletPassNotFound`, `ErrWalletUnauthorized`.

#### Errores de Aplicación (`internal/application/**`)
- **Transversal (`application`):** `ErrMissingIdempotencyKey`, `ErrIdempotencyConflict`.
- **Auth y Recuperación (`application/auth`, `application/customer`):** `ErrEmailAlreadyExists`, `ErrStaffNotFound`, `ErrWeakPassword`, `ErrInvalidResetToken`, `ErrResetWeakPassword`.
- **Negocios y Medios (`application/business`):** `ErrStorageUnavailable`, `ErrInvalidImage`, `ErrImageTooLarge`, `ErrImageDimensionsExceeded`, `ErrMapsURLUnresolvable`, `ErrMapsResolverUnavailable`, `ErrMapsResolverUpstream`.
- **Billeteras Digitales (`application/wallet`):** `ErrWalletProviderUnavailable`, `ErrCustomerNotEnrolledInBusiness`, `ErrWalletPushQuotaExceeded`.

### Apéndice C — Criterios de Aceptación Verificables (`v1.2`, `v2.0`, `v2.1`, `v2.2` y `v2.3`, Given / When / Then)

#### C1. Recuperación de contraseña (`RF13`)
- **Escenario feliz:** *Given* un usuario activo registrado con correo `ana@cafe.com`, *When* solicita recuperación (`forgot-password`) y confirma el token recibido dentro de 30 minutos con nueva contraseña válida (`8..128` bytes), *Then* su contraseña se actualiza con Argon2id, el token queda consumido de un solo uso y todos sus `refresh_tokens` previos quedan revocados.
- **Anti-enumeración y fallo SMTP:** *Given* un correo no registrado, un staff `INACTIVE` sin cuenta de cliente, o un servidor SMTP temporalmente caído, *When* se invoca `forgot-password`, *Then* responde `200 OK` con mensaje genérico sin filtrar existencia ni registrar el token en producción.
- **Contraseña inválida:** *Given* un token válido y una nueva contraseña de `< 8` o `> 128` bytes, *When* se invoca `reset-password`, *Then* responde `400 WEAK_PASSWORD` sin consumir el token.
- **Token vencido o reutilizado:** *Given* un token expirado (> 30 min) o ya usado, *When* se invoca `reset-password`, *Then* responde `400 INVALID_RESET_TOKEN` sin modificar la contraseña.
- **Sin SMTP en producción:** *Given* `ENV=production` y `SMTP_HOST=""`, *When* se invoca `forgot-password` o `reset-password`, *Then* responde `503 UNAVAILABLE` sin imprimir URLs ni tokens en logs.

#### C2. Ubicación principal y marca del negocio (`RF14`)
- **Escenario feliz:** *Given* un `Administrador` autenticado, *When* envía `PUT /api/v1/admin/business/profile` con `latitude: 20.967370`, `longitude: -89.592586`, `address: "Calle 60 #123, Mérida"`, `relevant_text: "¡Pasa por tu café y suma tu sello!"`, `brand_color: "#0f766e"`, *Then* la configuración se guarda en su `business_id` (`brand_color` normalizado a `"#0F766E"`, `200 OK`) y se dispara la sincronización silenciosa de pases del negocio.
- **Coordenadas inválidas o incompletas:** *Given* `latitude: 95.0`, `NaN` o `latitude: 20.9` con `longitude: null`, *When* intenta guardar, *Then* responde `422 VALIDATION_ERROR`.
- **Texto con caracteres de control/BiDi o color inválido:** *Given* `relevant_text` con `\n` o BiDi override, > 120 runes, o `brand_color: "#12345"`, *When* intenta guardar, *Then* responde `422 VALIDATION_ERROR`.
- **Limpieza de ubicación y restauración de color:** *Given* `latitude: null, longitude: null, brand_color: null`, *When* guarda, *Then* desactiva geofencing y restaura el color institucional por defecto (`200 OK`).

#### C3. Emisión Apple Wallet `.pkpass` y Google Wallet (`RF15`, `RF16`)
- **Escenario feliz Apple Wallet:** *Given* un `Cliente` inscrito en un negocio con programa de sellos, 3 sellos activos de 5, 1 cupón personal vigente, 1 cupón privado no asignado y ubicación configurada, *When* invoca `POST /api/v1/customer/wallet/apple/{business_id}`, *Then* recibe `200 OK` (`application/vnd.apple.pkpass`), un ZIP válido que contiene `pass.json` (con `qr_token`, `3 / 5`, únicamente el cupón elegible en `backFields`, `locations` y `authenticationToken` derivado por HMAC-SHA256), `manifest.json` con SHA-1 íntegros y `signature` PKCS#7 verificable; una segunda descarga reutiliza exactamente el mismo `serial_number` y `authenticationToken`.
- **Escenario feliz Google Wallet:** *Given* el mismo cliente y Google Wallet habilitado, *When* invoca `POST /api/v1/customer/wallet/google/{business_id}`, *Then* sincroniza `LoyaltyClass` y `LoyaltyObject` (con `QR_CODE`, `3 / 5`, cupón elegible en `textModulesData` y ubicación) y retorna `200 OK` con `save_url` que contiene un *skinny* JWT `RS256` verificable (solo `object_id`, `origins` válidos, sin `qr_token` ni PII en el payload del JWT).
- **Cliente no inscrito / sin programa:** *Given* un `Cliente` no inscrito en `B` (o `B` inexistente), *When* solicita un pase para `B`, *Then* recibe `404` uniforme. Si está inscrito pero el negocio no tiene programa configurado, recibe `404 LOYALTY_PROGRAM_NOT_CONFIGURED`.
- **Proveedor no configurado (degradación limpia):** *Given* un entorno sin credenciales de Apple o Google Wallet, *When* el cliente solicita ese proveedor, *Then* recibe `503 WALLET_PROVIDER_UNAVAILABLE` y el resto de Kupo opera normalmente.

#### C4. Apple PassKit Web Service (`RF17`)
- **Registro idempotente y límite de dispositivos:** *Given* un pase emitido con `serialNumber` y `authenticationToken` derivado, *When* iOS envía `POST .../registrations/{passTypeID}/{serial}` con `Authorization: ApplePass <token>`, *Then* el primer registro responde `201 Created`, un reintento idéntico responde `200 OK` y al intentar registrar un 11.º `deviceID` distinto para el mismo pase responde `409 Conflict`.
- **Consulta de pases actualizados (`GET /registrations`):** *Given* un `deviceID` registrado con pases modificados después de `passesUpdatedSince`, *When* iOS invoca `GET .../devices/{deviceID}/registrations/{passTypeID}`, *Then* responde `200 OK` con `lastUpdated` y `serialNumbers`; si no hay cambios o el `deviceID` no existe, responde `204 No Content`.
- **Descarga condicional (`GET /passes`) y baja (`DELETE /registrations`):** *Given* `GET .../passes/{passTypeID}/{serial}`, *Then* responde `200 OK` con `.pkpass` y `Last-Modified`, y con `If-Modified-Since` ≥ `Last-Modified` responde `304 Not Modified`; al enviar `DELETE .../registrations/{passTypeID}/{serial}` responde `200 OK` y elimina el registro.
- **Autenticación y logs:** *Given* `Authorization` inválida/ausente o `passTypeID` incorrecto, *Then* responde `401 Unauthorized` uniforme. *Given* `POST .../log` con payload válido ≤ 16 KiB, *Then* sanitiza caracteres de control, trunca a ≤ 512 bytes, registra con `source=apple_passkit_client` y responde `200 OK` (rechaza payloads > 16 KiB con `413`/`400`).

#### C5. Actualización push ante eventos y resiliencia (`RF18`)
- **Fallo externo no bloqueante:** *Given* un cliente con pase Apple/Google activo y APNs/Google API respondiendo `500` o timeout, *When* Recepción otorga `+1 sello` (`RF06`) o redime un cupón (`RF09`), *Then* la transacción ACID en PostgreSQL confirma normalmente (`200 OK`) y el error del push se registra sin afectar al operador.
- **Depuración `410 Unregistered` en Apple:** *Given* un dispositivo iOS cuyo token push devuelve `410` desde APNs, *When* se despacha la actualización, *Then* el registro de ese dispositivo se elimina automáticamente de PostgreSQL.
- **Cuota compartida Google Wallet:** *Given* un `LoyaltyObject` que ya consumió 3 notificaciones `TEXT_AND_NOTIFY` en las últimas 24 horas, *When* ocurre un cuarto evento, *Then* se ejecuta `PATCH` silencioso del objeto pero se omite `addMessage`.

#### C6. Alertas push de cupones por vencer (`RF19`)
- **Escenario feliz e idempotencia concurrente:** *Given* un cliente con pase activo y un cupón `ACTIVE` elegible (`starts_at <= now`, `expires_at` en 12 horas), *When* se invoca `POST /api/v1/internal/jobs/expiring-coupons` con `X-Internal-Job-Secret` válido dos veces consecutivas o en paralelo, *Then* exactamente **1** notificación push se dispara (`notified: 1`) y la segunda ejecución la omite (`skipped_duplicate: 1`).
- **Aislamiento de cupones no elegibles:** *Given* un cupón privado (`is_public = false`, `customer_id = NULL`), un cupón personal de otro cliente, un cupón futuro (`starts_at > now`), ya redimido o que vence en 72 horas, *When* corre el job, *Then* no envía notificación para ese cliente.
- **Cuota alcanzada (`skipped_quota`):** *Given* un `LoyaltyObject` de Google Wallet con 3 push enviados en las últimas 24h y un cupón por vencer en 12h, *When* corre el job, *Then* contabiliza `skipped_quota: 1` sin marcarlo como enviado definitivamente.
- **Seguridad del endpoint interno:** *Given* `INTERNAL_JOB_SECRET` ausente en el servidor, *Then* responde `503 Service Unavailable`; *Given* cabecera `X-Internal-Job-Secret` ausente/incorrecta, *Then* responde `401 Unauthorized`; *Given* cabecera `Origin` de navegador, *Then* responde `403 Forbidden`.

#### C7. Carga, Optimización y Eliminación de Imágenes de Marca (`RF20` + personalización `RF16`)
- **Escenario feliz subida de logo y hero:** *Given* un `Administrador` autenticado y Object Storage S3/R2 configurado, *When* sube un PNG/JPEG válido ≤ 2 MiB a `POST /api/v1/admin/business/assets/logo` y `POST /api/v1/admin/business/assets/hero`, *Then* el servidor redimensiona/comprime a ≤ 660×660 (`logo`) y 1032×336 (`hero`) eliminando EXIF, sube con clave `businesses/<biz_id>/<kind>-<sha256_12>.<ext>` y `Cache-Control: public, max-age=31536000, immutable`, guarda la URL pública en PostgreSQL (`200 OK`) y dispara sincronización silenciosa de Wallet.
- **Deduplicación y limpieza al reemplazar:** *Given* un negocio con `logo` previo `logo-aaa111.jpg`, *When* sube exactamente la misma imagen, *Then* no re-escribe ni borra en el bucket; *When* sube una imagen distinta `logo-bbb222.jpg`, *Then* persiste la nueva URL y elimina best-effort `logo-aaa111.jpg`.
- **Seguridad de carga (SVG, imagen corrupta, tamaño > 2 MiB, decompression bomb):** *Given* un archivo SVG, texto renombrado a `.png`, payload > 2 MiB o imagen > 4096×4096 px, *When* intenta subir, *Then* rechaza con `422` o `413` sin escribir nada en el bucket.
- **Eliminación y degradación limpia:** *Given* `DELETE /api/v1/admin/business/assets/logo`, *Then* limpia `logo_url`/`logo_object_key` en BD y borra el objeto del bucket (`200 OK`); *Given* almacenamiento S3/R2 no configurado, *When* intenta subir con `POST`, *Then* responde `503 STORAGE_UNAVAILABLE`.
- **Personalización enriquecida en Google Wallet (`RF16`):** *Given* un negocio con `logo_url`, `hero_image_url`, coordenadas y 2 cupones activos para el cliente, *When* sincroniza `LoyaltyClass` y `LoyaltyObject`, *Then* `LoyaltyClass` incluye `programLogo` (del negocio) y `heroImage`, y `LoyaltyObject` incluye `secondaryLoyaltyPoints` (`2 disponibles`) y `linksModuleData` (portal Kupo HTTPS + Google Maps).

#### C8. Redirección Automática de Sesión Activa y Continuidad de Refresco (`RF21`)
- **Escenario feliz por rol:** *Given* un usuario autenticado con rol `CUSTOMER` (o `RECEPTION` / `ADMIN`), *When* navega manualmente a `/`, `/login`, `/register/customer`, `/register/business`, `/forgot-password` o una ruta inexistente `/cualquier-ruta`, *Then* es redirigido automáticamente (`replace`) a `/app` (o `/reception` / `/admin`) sin mostrar el formulario de login ni requerir re-autenticación.
- **Continuidad tras expirar `access_token` (> 15 min) con `refresh_token` vigente:** *Given* un usuario cuyo `access_token` expiró pero conserva su cookie `refresh_token` válida (≤ 7 días), *When* abre `/login` o `/` (por ejemplo desde su acceso directo), *Then* `GET /api/v1/auth/me` recibe `401`, dispara automáticamente `POST /api/v1/auth/refresh`, reintenta `GET /api/v1/auth/me` (`200 OK`) y lo redirige directo a su panel sin pedir contraseña.
- **Caso borde `/reset-password` con y sin token:** *Given* un usuario con sesión activa en el navegador, *When* abre `/reset-password?token=abc123`, *Then* puede visualizar y usar la pantalla de restablecimiento de contraseña; *When* abre `/reset-password` sin parámetro `token`, *Then* es redirigido a su panel (`/app`, `/reception` o `/admin`).
- **Cierre de sesión (`Salir`) sin rebote:** *Given* un usuario autenticado dentro de su panel, *When* pulsa **Salir**, *Then* la sesión y cookies se limpian y navega a `/` (landing pública) permaneciendo ahí sin rebotar.
- **Visitante sin sesión:** *Given* un navegador sin cookies de sesión válidas (o con `refresh_token` expirado), *When* visita `/` o `/login`, *Then* visualiza la landing pública o el formulario de inicio de sesión normalmente; si visita una ruta inexistente `/foo`, redirige a `/`.

#### C9. Acceso Directo / Instalación PWA en el Home de cada Rol (`RF22`, `RNF14`)
- **Escenario feliz Chromium (`beforeinstallprompt`):** *Given* un usuario autenticado en el home de su rol (`/app`, `/reception` o `/admin`) en navegador Chromium con evento `beforeinstallprompt` disponible y fuera de modo `standalone`, *When* pulsa el botón **Instalar app / Acceso directo**, *Then* se abre el diálogo nativo del navegador para instalar **Kupo** con `start_url: "/login"` e ícono PNG; al confirmar la instalación, se muestra feedback positivo y el botón se oculta.
- **Escenario iOS Safari / navegadores sin prompt nativo:** *Given* un usuario autenticado en Safari iOS (o Firefox / navegador sin `beforeinstallprompt`), *When* pulsa el botón **Acceso directo**, *Then* se abre un modal accesible con pasos visuales claros adaptados a su plataforma (*Compartir → Agregar a pantalla de inicio* en iOS) y un botón **"Copiar enlace de acceso"** que copia `<origin>/login` con confirmación inmediata.
- **Ocultamiento en modo `standalone`:** *Given* un usuario que ya abrió Kupo desde el ícono instalado en su pantalla de inicio (`display-mode: standalone` o `navigator.standalone === true`), *When* entra al home de su rol, *Then* el botón de instalación no se muestra.
- **Seguridad del Service Worker (`RNF14`):** *Given* el Service Worker `sw.js` registrado y activo en un dispositivo compartido de mostrador, *When* un operador consulta `/api/v1/*` y luego cierra sesión, *Then* ninguna respuesta de `/api/v1/*` ni dato de usuario fue almacenado en Cache Storage.

#### C10. Selector de Ubicación, Resolución Segura de Google Maps y Dirección en Mis Sellos (`RF23`, `RF11`, `RF14`, `RF16`, `RNF15`)
- **Escenario feliz enlace largo de Google Maps:** *Given* un `Administrador` autenticado, *When* envía `POST /api/v1/admin/business/location/resolve-maps-url` con `https://www.google.com/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z/data=!3m1!4b1`, *Then* responde `200 OK` con `latitude: 20.967370`, `longitude: -89.592586` y `maps_url` canónica válida sin realizar llamadas de red innecesarias; al guardar el perfil (`PUT /api/v1/admin/business/profile`), persiste `latitude`, `longitude`, `address` y `maps_url`.
- **Escenario feliz enlace corto `maps.app.goo.gl`:** *Given* un enlace corto `https://maps.app.goo.gl/<codigo>` que redirige hacia `https://www.google.com/maps/place/.../@20.967370,-89.592586,17z`, *When* el Administrador lo resuelve, *Then* el resolver sigue el salto permitido bajo controles anti-SSRF y retorna `200 OK` con las coordenadas extraídas y la `maps_url` canónica.
- **Protección Anti-SSRF (`RNF15`):** *Given* una URL maliciosa (`http://169.254.169.254/latest/meta-data`, `https://evil.example/maps/@20.9,-89.5`, `https://127.0.0.1/maps`, `javascript:alert(1)`) o un redirect hacia un host fuera de la allowlist / IP privada, *When* intenta resolver o guardar `maps_url`, *Then* se rechaza con `422 INVALID_MAPS_URL` sin abrir ninguna conexión TCP a destinos no autorizados.
- **Enlace Google Maps sin coordenadas extraíbles:** *Given* `https://www.google.com/maps` (sin coordenadas ni lugar), *When* intenta resolver, *Then* responde `422 MAPS_URL_UNRESOLVABLE` con mensaje claro para ajustar el pin en el mapa.
- **Vista del Cliente en Mis Sellos (`RF11` + `RF23`) y Google Wallet (`RF16`):** *Given* un negocio con `address: "Calle 60 #123, Centro, Mérida"`, coordenadas `(20.967370, -89.592586)` y `maps_url` oficial guardada, *When* un `Cliente` inscrito consulta `GET /api/v1/customer/portal` y abre **Mis Sellos** (`/app/stamps`), *Then* visualiza la dirección legible y el botón **"Cómo llegar"** apuntando a `maps_url` (o al enlace por coordenadas si `maps_url` está vacío), y el pase de Google Wallet usa esa misma `EffectiveMapsURL()` en `linksModuleData`.
- **Degradación limpia de búsqueda y carga diferida:** *Given* el geocodificador externo (OSM Nominatim) temporalmente caído, *When* el Administrador entra a *Ubicación y Wallet*, *Then* puede seguir usando el mapa interactivo (arrastrando el pin), pegando un enlace de Google Maps o usando GPS sin bloquear el formulario; y los usuarios en `/app` o `/reception` nunca descargan el chunk de `leaflet`.
