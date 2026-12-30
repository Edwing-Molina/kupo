---
name: ux-ui-cupones
description: Diseña e implementa interfaces UX/UI para la plataforma B2B de cupones y lealtad, separando el dashboard administrativo de la vista móvil de canje rápido.
---

# Guía de Diseño UX/UI — App de Cupones y Lealtad

Aplica estas reglas siempre que crees vistas, componentes, formularios o pantallas.

## 1. Dos superficies, dos prioridades
Antes de diseñar, identifica a qué superficie pertenece la pantalla:
- **Vista de Canje / Cliente y Caja (Mobile-First):**
  - Diseña para uso con una sola mano y pantallas pequeñas.
  - Botones de acción principal (Canjear, Escanear QR, Sumar Sello) de mínimo `48px` de alto con alto contraste.
  - Cero animaciones pesadas ni texto innecesario; el estado del cupón (Válido, Expirado, Agotado) debe entenderse en menos de 1 segundo con color + ícono + etiqueta de texto.
- **Dashboard del Negocio (B2B Desktop/Tablet):**
  - Prioriza densidad informativa limpia: métricas clave arriba (cupones activos, tasa de canje, clientes recurrentes), tabla o lista escaneable debajo.
  - Formularios de creación de cupones con vista previa en vivo de cómo lo verá el cliente.

## 2. Reglas anti-diseño genérico
- Evita gradientes morados/neón genéricos y sombras excesivas.
- Usa una paleta sobria: 1 color neutro base, 1 color de acento de marca y colores semánticos estrictos (verde = válido/canjeado, ámbar = por vencer, rojo = expirado/error).
- Mantén una escala de espaciado consistente (`4px / 8px / 16px / 24px / 32px`) y máximo 2 familias tipográficas.

## 3. Estados obligatorios en cada componente
Ninguna pantalla o componente se considera terminado sin implementar los 4 estados:
1. **Loading:** Skeletons o estados de carga que no muevan el layout (*no layout shift*).
2. **Empty:** Estado vacío útil con un CTA claro (ej. "Aún no tienes campañas activas → Crear primer cupón").
3. **Error:** Mensajes accionables y claros (ej. "Este cupón alcanzó su límite de usos", nunca códigos HTTP crudos).
4. **Success / Feedback:** Confirmación visual inmediata al canjear o guardar (toast o pantalla de confirmación con folio).

## 4. Accesibilidad (WCAG AA)
- Contraste mínimo `4.5:1` en texto normal y `3:1` en textos grandes o botones.
- Todos los inputs con `<label>` explícito, estados `:focus-visible` claros y navegación completa por teclado en el dashboard B2B.
- Nunca dependas solo del color para indicar el estado de un cupón.

## 5. Criterio de salida
Antes de dar por terminada una interfaz:
1. Verifica que funcione en móvil (`375px`) y escritorio (`1280px`).
2. Confirma que los estados de carga, error y vacío estén implementados.
3. Resume brevemente qué decisiones de usabilidad tomaste para reducir fricción en el canje o la gestión.