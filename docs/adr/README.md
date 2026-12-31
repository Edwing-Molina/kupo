# Architecture Decision Records (ADRs) — Kupo

Índice de decisiones arquitectónicas derivadas del [ERS IEEE 830 v2.3](../specs/ERS-IEEE830-Kupo.md) y complementadas por los [Diseños de Arquitectura, Diagramas de Flujo y UML v2.0 / v2.1](../architecture/v2-wallet-design-and-uml.md), el [Diseño v2.2 de Enrutamiento de Sesión y Acceso Directo PWA](../architecture/v2.2-session-pwa-design-and-uml.md) y el [Diseño v2.3 de Selector de Ubicación y Resolución Google Maps](../architecture/v2.3-location-maps-design-and-uml.md).

| ADR | Título | Estado |
| :--- | :--- | :--- |
| [0001](./0001-arquitectura-clean-y-monorepo.md) | Clean Architecture en Go 1.23+, Estructura de Paquetes y Monorepo | Aceptado |
| [0002](./0002-modelo-postgresql-concurrencia-e-idempotencia.md) | Modelo Relacional PostgreSQL (`pgx/v5`), Concurrencia e Idempotencia | Aceptado |
| [0003](./0003-autenticacion-jwt-cookies-y-multitenancy.md) | Autenticación JWT en Cookies `HttpOnly`, Argon2id y Aislamiento Multi-tenant | Aceptado |
| [0004](./0004-frontend-react-vite-tailwind-y-qr.md) | Frontend React + TypeScript (Vite + Tailwind) y Flujo QR | Aceptado |
| [0005](./0005-contrato-api-errores-y-normalizacion.md) | Contrato API HTTP, Formato de Errores y Normalización de Datos | Aceptado |
| [0006](./0006-recuperacion-contrasena-smtp-y-seguridad.md) | Recuperación de Contraseña por Correo Electrónico (SMTP) y Endurecimiento Anti-Enumeración | Aceptado |
| [0007](./0007-apple-google-wallet-pases-y-criptografia.md) | Integración Nativa de Apple Wallet (`.pkpass`, PassKit, APNs) y Google Wallet (API + *Skinny* JWT) | Aceptado |
| [0008](./0008-wallet-persistencia-concurrencia-y-despacho-cloud-run.md) | Persistencia Wallet, Concurrencia de Cuotas, Despacho en Cloud Run y Job de Vencimientos | Aceptado |
| [0009](./0009-personalizacion-wallet-y-storage-s3-r2.md) | Personalización Visual de Pases Wallet y Object Storage S3/R2 Optimizado (Go stdlib puro) | Aceptado |
| [0010](./0010-redireccion-sesion-y-acceso-directo-pwa.md) | Redirección Automática de Sesión Activa y Acceso Directo PWA (`v2.2`) | Aceptado |
| [0011](./0011-ubicacion-desacoplada-leaflet-y-resolucion-google-maps.md) | Selector Interactivo de Ubicación Desacoplado (Leaflet/OSM), Resolución Anti-SSRF de Enlaces Google Maps y Dirección en Mis Sellos (`v2.3`) | Aceptado |
