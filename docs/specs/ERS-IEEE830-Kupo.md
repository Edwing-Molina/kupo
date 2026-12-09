# Especificación de Requisitos de Software (ERS) — Kupo

## Ficha del Documento

| Fecha | Revisión | Autor(es) | Verificado por |
| :--- | :--- | :--- | :--- |
| 08/12/2026 | v1.1 | Edwing Molina | Edwing Molina |

---

## 1. Introducción

### 1.1 Propósito
El presente documento tiene como propósito definir de forma completa, clara y verificable los requisitos funcionales, no funcionales y de interfaces externas para el desarrollo de **Kupo**, una aplicación web (Frontend y Backend) orientada a negocios físicos para la gestión de programas de lealtad basados en sellos/visitas y cupones de descuento o recompensa.

Este documento está dirigido al equipo de desarrollo (arquitectura, backend, frontend y QA) como contrato base para el diseño técnico (`02-adr-design`), la implementación dirigida por pruebas (`03-tdd-implement`) y la verificación de calidad (`04-qa-verify`).

### 1.2 Alcance
El producto de software a desarrollar se denomina **Kupo**.

**Qué hará el sistema (v1.0):**
- Permitirá que múltiples negocios físicos se registren y operen de forma independiente dentro de la misma plataforma (arquitectura multi-negocio / multi-tenant).
- Permitirá a cada **Administrador** configurar su programa de lealtad por sellos/visitas, gestionar cuentas de **Recepción**, crear cupones flexibles (porcentaje, monto fijo o recompensa personalizada), revocar cupones y consultar el resumen de actividad de su negocio.
- Permitirá al personal de **Recepción** registrar clientes en mostrador, identificarlos mediante **código QR** o **número de teléfono**, otorgar sellos por visita y confirmar la redención de cupones de forma atómica e idempotente.
- Permitirá a los **Clientes** registrarse por autoservicio, visualizar su código QR personal, consultar su progreso de sellos por negocio y consultar sus cupones disponibles e historial.

**Qué NO hará el sistema en esta versión (Fuera de alcance v1.0):**
- Acumulación de puntos por monto de compra o niveles VIP (se contemplan para evoluciones futuras del sistema de lealtad).
- Acumulación de múltiples cupones (stacking) en una misma redención.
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
| **Kupo** | Aplicación web multi-negocio de gestión de programas de lealtad por sellos y cupones para comercios físicos. |
| **Multi-tenant / Multi-negocio** | Capacidad del sistema para dar servicio a múltiples negocios independientes aislando estrictamente sus datos mediante un identificador de negocio (`business_id`). |
| **Sello / Visita** | Unidad de progreso registrada por Recepción cuando un cliente realiza una visita válida en un negocio físico. |
| **Redención** | Acción confirmada por Recepción mediante la cual se consume un cupón válido para un cliente específico. |
| **Idempotencia** | Propiedad que garantiza que reintentar la misma operación con la misma clave (`Idempotency-Key`) produce el mismo resultado sin duplicar efectos (sin doble sello ni doble redención). |
| **QR** | Código de respuesta rápida (*Quick Response*) asociado al perfil del cliente o a un cupón para su escaneo rápido en mostrador. |
| **UTC** | Tiempo Universal Coordinado (*Coordinated Universal Time*), estándar único para almacenar y comparar fechas en el sistema. |
| **ISO 4217** | Estándar internacional de códigos de moneda de 3 letras (ej. `MXN`, `USD`). |

### 1.5 Referencias

| Título del Documento | Autor / Organización | Fecha / Versión |
| :--- | :--- | :--- |
| Standard IEEE 830-1998 (*Recommended Practice for Software Requirements Specifications*) | IEEE Computer Society | 1998 |
| Guía de Orquestación y Arquitectura de `cupones-app` (`AGENTS.md`) | Edwing Molina | 2026 / v1.0 |
| Reglas de Clean Architecture y Guardrails de Dominio (`.agents/rules/`) | Edwing Molina | 2026 / v1.0 |

### 1.6 Panorama General
Este documento se organiza en cuatro secciones principales conforme al estándar IEEE 830-1998:
- **Sección 1 (Introducción):** Establece propósito, alcance, responsables, glosario y referencias.
- **Sección 2 (Descripción General):** Presenta la perspectiva de Kupo, sus funciones principales, perfiles de usuario, restricciones y supuestos.
- **Sección 3 (Requisitos Específicos):** Detalla las interfaces externas, los requerimientos funcionales (`RF01`–`RF12`) y los requerimientos no funcionales (`RNF01`–`RNF10`).
- **Sección 4 (Apéndices):** Incluye la matriz de trazabilidad entre requisitos y el catálogo preliminar de errores de dominio.

---

## 2. Descripción General

### 2.1 Perspectiva del Producto
**Kupo** es una aplicación web completa e independiente diseñada bajo un modelo cliente-servidor:
- **Backend:** Servicio web REST en **Go 1.23+** (`net/http` estándar) estructurado con **Clean Architecture** (`domain`, `application`, `infrastructure`) y persistencia relacional transaccional en **PostgreSQL**.
- **Frontend:** Aplicación web responsive accesible desde navegadores móviles (para Clientes y Recepción) y de escritorio/tablet (para Recepción y Administrador).

Kupo no depende de un ERP ni de un sistema POS externo para operar; funciona como plataforma autosuficiente para negocios físicos que desean digitalizar sus tarjetas de sellos y cupones.

### 2.2 Funcionalidad del Producto
Las funciones principales de Kupo se agrupan en cinco módulos de negocio:

1. **Gestión de Negocios y Accesos:** Registro autoservicio de negocios (Administrador), autenticación de los tres roles y alta/desactivación de cuentas de Recepción.
2. **Gestión de Clientes:** Registro de clientes por autoservicio o desde mostrador (Recepción), generación de código QR personal e identificación por QR o teléfono.
3. **Programa de Lealtad por Sellos:** Configuración de meta de sellos y recompensa por negocio, registro de visitas en mostrador y emisión automática de cupón de lealtad al completar la tarjeta.
4. **Gestión de Cupones Flexibles:** Creación de cupones de campaña o de lealtad con tres tipos de beneficio (porcentaje, monto fijo o recompensa personalizada), validación/preview sin consumo y revocación.
5. **Redención y Seguimiento:** Confirmación atómica e idempotente de redenciones en mostrador por Recepción y consulta de historial/métricas básicas.

```mermaid
flowchart LR
    Admin["Administrador"]
    Recep["Recepción"]
    Client["Cliente"]

    Admin --> F1["Registrar Negocio y Configurar Sellos"]
    Admin --> F2["Gestionar Cuentas de Recepción"]
    Admin --> F3["Crear y Revocar Cupones"]
    Admin --> F4["Consultar Historial y Resumen"]

    Recep --> F5["Registrar Cliente en Mostrador"]
    Recep --> F6["Identificar Cliente (QR / Teléfono)"]
    Recep --> F7["Registrar Sello / Visita"]
    Recep --> F8["Validar y Confirmar Redención de Cupón"]

    Client --> F9["Registrarse por Autoservicio"]
    Client --> F10["Mostrar QR Personal"]
    Client --> F11["Consultar Tarjeta de Sellos y Cupones"]
```

### 2.3 Características y Perfiles de los Usuarios

| Tipo de Usuario | Nivel de Formación / Experiencia | Actividades Principales en el Sistema |
| :--- | :--- | :--- |
| **Administrador** | Básico / Medio (dueño o encargado de negocio físico) | Registra su negocio, configura la meta de sellos y recompensas, crea/desactiva cuentas de Recepción, crea y revoca cupones, y consulta métricas e historial de redenciones de su negocio. |
| **Recepción** | Básico (personal de caja o mostrador) | Da de alta clientes en mostrador, escanea el QR del cliente o lo busca por teléfono, registra visitas/sellos, valida cupones y confirma la redención física de cupones. |
| **Cliente** | Básico (consumidor final desde smartphone) | Se registra por autoservicio, inicia sesión, muestra su código QR personal en el negocio, consulta su avance de sellos por negocio y revisa sus cupones disponibles e historial. |

### 2.4 Restricciones
- **Arquitectura y lenguaje Backend:** Desarrollado en **Go 1.23+** con librería estándar `net/http`, siguiendo estrictamente **Clean Architecture** (`internal/domain`, `internal/application`, `internal/infrastructure`).
- **Persistencia:** Base de datos relacional **PostgreSQL** con transacciones ACID y control de concurrencia.
- **Precisión financiera y temporal:** Prohibido el uso de punto flotante (`float64`) para dinero; montos almacenados en enteros (`int64`, centavos) con código de moneda ISO 4217. Todas las fechas en **UTC**.
- **Roles cerrados:** El sistema contempla exclusivamente los roles `Administrador`, `Recepción` y `Cliente`.
- **Operación web y escaneo QR:** La interfaz web debe operar sobre HTTPS en navegadores modernos para permitir el acceso a la cámara del dispositivo en Recepción.

### 2.5 Suposiciones y Dependencias
- Los negocios y clientes cuentan con conexión estable a Internet al momento de registrar visitas o redimir cupones.
- El dispositivo utilizado por Recepción cuenta con cámara para escaneo de QR; en caso de no disponer de cámara o presentar fallo, se utilizará la búsqueda por número de teléfono como mecanismo alterno.
- Existe una instancia operativa de PostgreSQL accesible desde el backend Go.
- Los requisitos descritos en esta versión v1.0 se consideran línea base estable para iniciar el diseño arquitectónico.

---

## 3. Requisitos Específicos

### 3.1 Requisitos de Interfaces Externas

#### 3.1.1 Interfaces de Usuario
- **Portal del Cliente (Mobile-first):**
  - Pantalla de registro e inicio de sesión (teléfono/correo y contraseña).
  - Tarjeta digital con código QR personal visible a pantalla completa para facilitar el escaneo.
  - Vista de negocios donde participa con barra/cuadrícula visual de sellos acumulados vs. meta.
  - Lista de cupones activos (de campaña y de lealtad ganados) con estado, vigencia y condiciones.
- **Panel de Recepción (Móvil / Tablet / Escritorio):**
  - Escáner de cámara QR integrado y barra de búsqueda rápida por número de teléfono.
  - Vista rápida del perfil del cliente: sellos actuales en el negocio y cupones redimibles.
  - Botones claros de acción con confirmación visual: *“Registrar visita (+1 sello)”*, *“Registrar cliente rápido”* y *“Validar / Confirmar redención”*.
  - Opción de ingresar monto de compra cuando el cupón sea de porcentaje o monto fijo para visualizar el descuento calculado antes de confirmar.
- **Panel de Administrador (Escritorio / Responsive):**
  - Gestión del perfil del negocio y configuración del programa de sellos.
  - Alta, listado y activación/desactivación de cuentas de Recepción.
  - Formulario de creación de cupones (selección de tipo de beneficio, modalidad, vigencia, límites y condiciones) y acción de revocación.
  - Vista de resumen e historial filtrable de sellos otorgados y cupones redimidos.

#### 3.1.2 Interfaces de Hardware
- **Clientes:** Smartphone con navegador web moderno y pantalla capaz de mostrar un código QR legible.
- **Recepción:** Smartphone, tablet o computadora con navegador web; cámara trasera o webcam opcional para lectura de QR (con teclado/pantalla táctil como alternativa para captura de teléfono).
- **Administrador:** Computadora, tablet o smartphone con navegador web y conexión a Internet.

#### 3.1.3 Interfaces de Software
- **Navegadores compatibles:** Versiones recientes de Google Chrome, Mozilla Firefox, Microsoft Edge y Safari (iOS/macOS).
- **Motor de base de datos:** PostgreSQL 15 o superior, conectado mediante driver nativo de Go con consultas 100% parametrizadas.
- **Runtime Backend:** Go 1.23+ compilado a binario nativo (Linux/Windows).

#### 3.1.4 Interfaces de Comunicación
- Comunicación Frontend ↔ Backend mediante **API REST** sobre **HTTPS (TLS 1.2+)** usando formato **JSON (`application/json; charset=utf-8`)**.
- Autenticación mediante tokens seguros (JWT en cookie `HttpOnly; Secure; SameSite` o cabecera `Authorization: Bearer`).
- Soporte de cabecera/campo `Idempotency-Key` en operaciones mutables críticas (otorgamiento de sellos y redención de cupones).

---

### 3.2 Requerimientos Funcionales

#### RF01 — Registro de Negocio y Cuenta de Administrador

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF01` |
| **Nombre del Requerimiento** | Registro de Negocio y Cuenta de Administrador |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir que un dueño de negocio se registre por autoservicio creando simultáneamente un nuevo negocio (`business_id`) y su cuenta inicial con rol `Administrador`. |
| **Entradas / Precondiciones** | Nombre del negocio, moneda por defecto (ISO 4217, ej. `MXN`), zona horaria IANA del negocio (ej. `America/Merida`), nombre del administrador, correo electrónico único y contraseña que cumpla la política de seguridad. |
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
| **Entradas / Precondiciones** | Usuario autenticado con rol `Administrador`. Para creación: nombre, correo único y contraseña inicial. Para desactivación: ID de la cuenta de Recepción perteneciente al mismo `business_id`. |
| **Resultados / Criterios de Aceptación** | La cuenta creada queda asociada al `business_id` del Administrador. Al desactivar una cuenta de Recepción, su estado pasa a `INACTIVE` y se bloquea inmediatamente cualquier operación o inicio de sesión posterior. Un Administrador no puede ver ni modificar cuentas de otro negocio (`403` / `404`). |
| **RNF Asociados** | `RNF03`, `RNF04`, `RNF05` |

#### RF04 — Registro e Identificación de Clientes

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF04` |
| **Nombre del Requerimiento** | Registro e Identificación de Clientes |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir el registro de `Clientes` con cuenta global única en Kupo tanto por autoservicio web como desde mostrador por `Recepción`, asignando automáticamente un token QR personal opaco único (UUID/ULID no secuencial) y permitiendo su búsqueda posterior mediante código QR o número de teléfono. |
| **Entradas / Precondiciones** | Nombre del cliente, identificador de acceso (número de teléfono normalizado único y/o correo electrónico único) y contraseña que cumpla la política de seguridad. Un mismo cliente podrá acumular tarjetas de sellos independientes en múltiples negocios usando su misma cuenta y QR. |
| **Resultados / Criterios de Aceptación** | Se crea el cliente con un token QR opaco único e inmutable (nunca ID numérico incremental ni teléfono en texto plano). Recepción puede localizar al cliente escaneando su QR o buscando por su teléfono exacto. Teléfonos o correos duplicados retornan `409 Conflict`. |
| **RNF Asociados** | `RNF01`, `RNF03`, `RNF05` |

#### RF05 — Configuración del Programa de Lealtad por Sellos

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF05` |
| **Nombre del Requerimiento** | Configuración del Programa de Lealtad por Sellos |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` configurar el programa de lealtad por sellos de su negocio, definiendo la meta de sellos requerida (`stamps_goal > 0`), la plantilla de cupón de recompensa que se otorgará al completarla, una vigencia opcional para los sellos acumulados (en días, semanas, meses o años; o sin caducidad) y un límite opcional anti-fraude de sellos por día por cliente. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado; `stamps_goal` entero positivo (ej. `5`, `8`, `10`), definición del beneficio del cupón recompensa (porcentaje, monto fijo o recompensa personalizada), días de vigencia del cupón otorgado, vigencia opcional de sellos (`stamp_expiration_value > 0` + `stamp_expiration_unit` en `DAYS \| WEEKS \| MONTHS \| YEARS`, o nulo si no caducan) y opcionalmente `max_stamps_per_day` (`>= 1`). |
| **Resultados / Criterios de Aceptación** | La configuración se guarda asociada al `business_id`. Valores inválidos (`stamps_goal <= 0`, porcentaje fuera de `1..100`, monto fijo `<= 0`, unidad de vigencia inválida) son rechazados con `422 Unprocessable Entity`. |
| **RNF Asociados** | `RNF04`, `RNF07` |

#### RF06 — Registro de Visita / Sello y Emisión Automática de Recompensa

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF06` |
| **Nombre del Requerimiento** | Registro de Visita / Sello y Emisión Automática de Recompensa |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir a `Recepción` registrar un sello/visita para un cliente identificado por QR o teléfono en su negocio, incrementando de forma atómica e idempotente su contador de sellos (respetando `max_stamps_per_day` según la zona horaria IANA del negocio) y generando automáticamente un cupón personal de lealtad cuando alcance o supere la meta vigente (`stamps_goal`), conservando cualquier sello excedente para el siguiente ciclo. |
| **Entradas / Precondiciones** | Usuario `Recepción` activo y autenticado, negocio con programa de sellos activo, cliente válido (`qr_code` o `phone`) e `Idempotency-Key` obligatoria. |
| **Resultados / Criterios de Aceptación** | En una sola transacción en PostgreSQL: (1) si se reintenta la misma `Idempotency-Key`, devuelve el resultado previo sin sumar otro sello; (2) si se excede `max_stamps_per_day` en el día local del negocio (calculado con su zona horaria IANA), rechaza con `409`/`422`; (3) el nuevo sello se registra con su `expires_at` en UTC según la vigencia configurada (o `NULL` si no caduca); (4) contando únicamente sellos no consumidos y vigentes (`expires_at IS NULL OR expires_at > now`), si `active_stamps >= stamps_goal`, se consumen primero los `stamps_goal` sellos más próximos a vencer (FIFO/FEFO), se emite un cupón personal `ACTIVE` vinculado al cliente y al negocio, y se conserva cualquier sello excedente vigente para el siguiente ciclo. |
| **RNF Asociados** | `RNF01`, `RNF02`, `RNF04`, `RNF07` |

#### RF07 — Creación de Cupones Configurables por el Administrador

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF07` |
| **Nombre del Requerimiento** | Creación de Cupones Configurables por el Administrador |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Administrador` crear cupones de campaña propios de su negocio eligiendo el tipo de beneficio (`PERCENTAGE`, `FIXED_AMOUNT` o `FREE_REWARD`), sus condiciones de uso, límites globales y ventana de vigencia en UTC. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado. Código normalizable (`[A-Z0-9_-]{3,32}`, único por negocio), visibilidad (`is_public`: público para clientes del negocio o privado por código), `discount_type`: (a) `PERCENTAGE` con valor entero `1..100` y opcionales `min_order_amount` y `max_discount_amount`; (b) `FIXED_AMOUNT` con `amount > 0` (`int64`) y moneda ISO 4217; (c) `FREE_REWARD` con título/descripción no vacía. Además: `max_uses > 0`, `starts_at` y `expires_at` en UTC con `expires_at > starts_at`. |
| **Resultados / Criterios de Aceptación** | El cupón se crea en estado `ACTIVE` con código en mayúsculas, `used_count = 0` y asociado al `business_id` (`201 Created`). Una vez creado, sus reglas son **inmutables** (no se edita; solo puede pasar a `REVOKED` mediante `RF10` para preservar la auditoría de redenciones). Códigos duplicados dentro del mismo negocio retornan `409 Conflict`; violaciones de invariantes retornan `422 Unprocessable Entity`. |
| **RNF Asociados** | `RNF04`, `RNF07` |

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
| **Resultados / Criterios de Aceptación** | (1) Si se repite la misma `(coupon_id, customer_id, idempotency_key)`, retorna `200 OK` con la redención original sin volver a incrementar `used_count`. (2) Si el cliente ya redimió el cupón con otra clave, falla con `409 Conflict`. (3) Bajo peticiones concurrentes por el último uso disponible (`max_uses - used_count = 1`), exactamente **1** transacción tiene éxito y el resto falla con `409 Conflict`. (4) Se registra el ID del operador de Recepción que confirmó, el descuento aplicado y la marca temporal `redeemed_at` en UTC. |
| **RNF Asociados** | `RNF01`, `RNF02`, `RNF04`, `RNF05`, `RNF07` |

#### RF10 — Revocación / Desactivación de Cupones

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF10` |
| **Nombre del Requerimiento** | Revocación / Desactivación de Cupones |
| **Prioridad** | Media |
| **Descripción** | El sistema deberá permitir al `Administrador` revocar un cupón perteneciente a su negocio para impedir nuevas validaciones o redenciones sin eliminar el registro ni su historial previo. |
| **Entradas / Precondiciones** | Usuario `Administrador` autenticado e identificador/código del cupón perteneciente a su `business_id`. |
| **Resultados / Criterios de Aceptación** | El estado del cupón cambia a `REVOKED` (`200 OK`). Revocar un cupón ya revocado es idempotente. Toda validación o redención posterior falla con `ErrCouponRevoked` (`422 Unprocessable Entity`). |
| **RNF Asociados** | `RNF04`, `RNF07` |

#### RF11 — Consulta de QR Personal, Tarjeta de Sellos y Cupones del Cliente

| Campo | Detalle |
| :--- | :--- |
| **ID del Requerimiento** | `RF11` |
| **Nombre del Requerimiento** | Consulta de QR Personal, Tarjeta de Sellos y Cupones del Cliente |
| **Prioridad** | Alta |
| **Descripción** | El sistema deberá permitir al `Cliente` autenticado visualizar su código QR personal (token opaco), consultar su progreso de sellos en cada negocio donde haya registrado visitas, ver sus cupones personales disponibles, ver los cupones de campaña públicos (`is_public = true`) vigentes de los negocios donde esté dado de alta y consultar su historial de redenciones. |
| **Entradas / Precondiciones** | Usuario `Cliente` autenticado. |
| **Resultados / Criterios de Aceptación** | Retorna exclusivamente la información perteneciente al `customer_id` autenticado: QR personal, lista de tarjetas de sellos (`current_stamps` / `stamps_goal` por negocio), cupones personales y cupones de campaña públicos activos de esos negocios, ordenados por estado/expiración. El Cliente no tiene acceso a acciones de redención directa ni a datos de otros clientes. |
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

---

### 3.3 Requerimientos No Funcionales

#### 3.3.1 Rendimiento / Desempeño
- **`RNF01` — Tiempo de respuesta:** El 95% (p95) de las solicitudes a los endpoints de la API REST (validación, redención, registro de sellos y consultas paginadas) deberá responder en **menos de 300 ms** bajo carga normal de operación.
- **`RNF02` — Concurrencia y atomicidad:** El sistema deberá soportar múltiples operaciones simultáneas en recepción sin condiciones de carrera (*race conditions* / TOCTOU). Toda actualización de `used_count` y conteo de sellos deberá ejecutarse de forma atómica en PostgreSQL y validarse mediante pruebas concurrentes con `go test -race`.

#### 3.3.2 Seguridad
- **`RNF03` — Autenticación y resguardo de credenciales:** Las contraseñas deberán almacenarse únicamente mediante funciones de hash criptográfico resistentes a fuerza bruta (**Argon2id** o **bcrypt** con costo adecuado). Nunca se registrarán contraseñas, tokens ni secretos en logs (`log/slog`) ni respuestas HTTP.
- **`RNF04` — Control de acceso (RBAC) y aislamiento multi-negocio:** Cada operación protegida deberá verificar el rol (`Administrador`, `Recepción`, `Cliente`) y filtrar obligatoriamente por `business_id` en el backend (nunca confiar en un `business_id` manipulado por el cliente para acceso administrativo/recepción).
- **`RNF05` — Seguridad web y de datos:** Comunicación obligatoria sobre HTTPS/TLS en producción; consultas SQL 100% parametrizadas; límites de tamaño de cuerpo (`http.MaxBytesReader`); timeouts explícitos en `http.Server` (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`); y protección básica contra enumeración/fuerza bruta de códigos y credenciales.

#### 3.3.3 Fiabilidad y Disponibilidad
- **`RNF06` — Disponibilidad y observabilidad:** El sistema tendrá una disponibilidad objetivo del **99.5%**, exponiendo un endpoint de salud (`GET /healthz`), logs estructurados en JSON (`log/slog`) y apagado ordenado (*graceful shutdown*) ante señales del sistema operativo.
- **`RNF07` — Integridad financiera, temporal e idempotencia:** Todos los montos monetarios se procesarán en unidades enteras mínimas (`int64`, centavos) con piso en `0`; todas las marcas temporales se almacenarán y compararán en **UTC**; y las operaciones de redención y sellos soportarán idempotencia persistida en PostgreSQL.

#### 3.3.4 Mantenibilidad
- **`RNF08` — Arquitectura, calidad y pruebas:** El backend deberá respetar estrictamente las fronteras de **Clean Architecture** (`infrastructure → application → domain`), pasar `gofmt -s`, `golangci-lint run`, `govulncheck ./...` y `go test -race -cover ./...` en GitHub Actions, con cobertura objetivo **≥ 90%** en `internal/domain/**` y **≥ 85%** en `internal/application/**`.

#### 3.3.5 Portabilidad
- **`RNF09` — Compatibilidad Web Responsive:** El frontend deberá adaptarse correctamente a pantallas móviles (desde 360px de ancho), tablets y escritorio en navegadores modernos (Chrome, Firefox, Edge, Safari).
- **`RNF10` — Portabilidad de despliegue:** El backend compilado en Go 1.23+ y el esquema de migraciones de PostgreSQL deberán poder ejecutarse indistintamente en entornos Linux, Windows o contenedores Docker mediante configuración por variables de entorno.

---

## 4. Apéndices

### Apéndice A — Matriz de Trazabilidad (RF ↔ Roles ↔ RNF)

| RF | Nombre | Roles Autorizados | RNF Asociados |
| :--- | :--- | :--- | :--- |
| `RF01` | Registro de Negocio y Administrador | Público (crea Administrador) | `RNF01`, `RNF03`, `RNF04`, `RNF05` |
| `RF02` | Autenticación y Cierre de Sesión | Administrador, Recepción, Cliente | `RNF01`, `RNF03`, `RNF04`, `RNF05` |
| `RF03` | Gestión de Cuentas de Recepción | Administrador | `RNF03`, `RNF04`, `RNF05` |
| `RF04` | Registro e Identificación de Clientes | Público (Cliente), Recepción | `RNF01`, `RNF03`, `RNF05` |
| `RF05` | Configuración de Programa de Sellos | Administrador | `RNF04`, `RNF07` |
| `RF06` | Registro de Visita / Sello y Recompensa | Recepción | `RNF01`, `RNF02`, `RNF04`, `RNF07` |
| `RF07` | Creación de Cupones Configurables | Administrador | `RNF04`, `RNF07` |
| `RF08` | Validación / Preview de Cupón | Recepción, Cliente | `RNF01`, `RNF04`, `RNF07` |
| `RF09` | Redención Confirmada por Recepción | Recepción | `RNF01`, `RNF02`, `RNF04`, `RNF05`, `RNF07` |
| `RF10` | Revocación de Cupones | Administrador | `RNF04`, `RNF07` |
| `RF11` | Consulta de QR, Sellos y Cupones | Cliente | `RNF01`, `RNF04`, `RNF09` |
| `RF12` | Historial y Resumen del Negocio | Administrador | `RNF01`, `RNF04` |

### Apéndice B — Catálogo Preliminar de Errores de Dominio

Estos errores centinela servirán de base para `internal/domain/**` y su mapeo HTTP en `02-adr-design`:
- `ErrCouponNotFound`, `ErrCouponCodeAlreadyExists`, `ErrInvalidCouponCode`
- `ErrInvalidDiscount`, `ErrInvalidDateRange`, `ErrInvalidMaxUses`
- `ErrCouponExpired`, `ErrCouponNotStarted`, `ErrCouponRevoked`, `ErrCouponExhausted`
- `ErrCouponAlreadyRedeemedByUser`, `ErrCurrencyMismatch`, `ErrMinOrderNotMet`
- `ErrCustomerNotFound`, `ErrPhoneAlreadyExists`, `ErrStampDailyLimitReached`
- `ErrLoyaltyProgramNotConfigured`, `ErrUnauthorized`, `ErrForbidden`
