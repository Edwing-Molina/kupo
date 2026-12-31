import { ApiError } from './api';

const ERROR_MESSAGES: Record<string, string> = {
  BAD_REQUEST: 'Revisa los datos ingresados; hay un campo incompleto o con formato incorrecto.',
  UNAUTHORIZED: 'Correo, teléfono o contraseña incorrectos. Verifica tus datos e intenta de nuevo.',
  FORBIDDEN: 'No tienes permiso para realizar esta acción o tu cuenta fue desactivada.',
  COUPON_NOT_FOUND: 'No encontramos un cupón con ese código en este negocio.',
  CUSTOMER_NOT_FOUND: 'No encontramos ningún cliente registrado con ese teléfono o QR.',
  STAFF_NOT_FOUND: 'No se encontró la cuenta de personal seleccionada.',
  LOYALTY_PROGRAM_NOT_CONFIGURED: 'Aún no se ha configurado el programa de sellos de este negocio. Pide al Administrador configurarlo primero.',
  COUPON_CODE_ALREADY_EXISTS: 'Ya existe un cupón con ese mismo código en tu negocio. Prueba con otro nombre.',
  EMAIL_ALREADY_EXISTS: 'Ese correo electrónico ya está registrado. Intenta iniciar sesión o usa otro correo.',
  PHONE_ALREADY_EXISTS: 'Ese número de teléfono o correo ya tiene una cuenta en Kupo. Intenta iniciar sesión.',
  COUPON_EXHAUSTED: 'Este cupón ya alcanzó su límite máximo de usos disponibles.',
  COUPON_ALREADY_REDEEMED: 'Este cliente ya canjeó este cupón anteriormente (máximo 1 uso por persona).',
  STAMP_DAILY_LIMIT_REACHED: 'Este cliente ya alcanzó el máximo de sellos permitidos por hoy en tu negocio.',
  IDEMPOTENCY_CONFLICT: 'Esta operación ya se procesó con otros datos. Actualiza la pantalla para iniciar una nueva.',
  COUPON_EXPIRED: 'Este cupón ya venció y no puede aplicarse.',
  COUPON_NOT_STARTED: 'Este cupón todavía no inicia su fecha de vigencia.',
  COUPON_REVOKED: 'Este cupón fue desactivado por el negocio.',
  CURRENCY_MISMATCH: 'La moneda de la compra no coincide con la moneda del cupón.',
  MIN_ORDER_NOT_MET: 'El monto de compra no alcanza el mínimo requerido para usar este cupón.',
  RATE_LIMITED: 'Demasiados intentos en poco tiempo. Espera un momento e inténtalo de nuevo.',
  INVALID_RESET_TOKEN: 'El enlace de recuperación es inválido o ha expirado. Solicita uno nuevo.',
  WEAK_PASSWORD: 'La contraseña debe tener entre 8 y 128 caracteres.',
  WALLET_PROVIDER_UNAVAILABLE: 'Esta billetera digital aún no está habilitada en el servidor.',
  WALLET_DEVICE_LIMIT_REACHED: 'Alcanzaste el límite máximo de dispositivos vinculados a esta tarjeta.',
  STORAGE_UNAVAILABLE: 'El almacenamiento de imágenes no está habilitado en el servidor todavía.',
  INVALID_MAPS_URL: 'Solo se permiten enlaces oficiales de Google Maps con https:// (ej. maps.app.goo.gl o google.com/maps).',
  MAPS_URL_UNRESOLVABLE: 'No pudimos extraer coordenadas de ese enlace. Copia el enlace de un lugar específico en Google Maps o ajusta el pin en el mapa.',
  MAPS_RESOLVER_UNAVAILABLE: 'El servicio de extracción de enlaces de Google Maps no está habilitado todavía.',
  MAPS_RESOLVER_UPSTREAM_ERROR: 'No pudimos contactar a Google Maps en este momento. Intenta de nuevo o ajusta el pin en el mapa.',
  PAYLOAD_TOO_LARGE: 'La imagen es demasiado pesada. El tamaño máximo permitido es de 2 MB.',
  INTERNAL_ERROR: 'Ocurrió un problema inesperado en el servidor. Intenta de nuevo en unos segundos.',
};

const VALIDATION_HINTS: Array<[string, string]> = [
  ['password must be between', 'La contraseña debe tener entre 8 y 128 caracteres.'],
  ['invalid E.164 phone', 'Ingresa un número de teléfono válido (por ejemplo 10 dígitos locales).'],
  ['invalid email', 'Ingresa un correo electrónico válido (ejemplo: nombre@correo.com).'],
  ['invalid ISO 4217 currency', 'Selecciona una moneda válida de 3 letras (ej. MXN, USD).'],
  ['invalid WGS 84 coordinates', 'Ingresa latitud (-90 a 90) y longitud (-180 a 180) válidas en pareja, o deja ambos campos vacíos.'],
  ['invalid hex brand color', 'El color de marca debe ser hexadecimal válido (ej. #0F766E).'],
  ['invalid business address', 'La dirección debe tener máximo 200 caracteres y sin caracteres especiales de control.'],
  ['invalid business relevant text', 'El mensaje de cercanía debe tener máximo 120 caracteres y sin saltos de línea.'],
  ['invalid business asset kind', 'Tipo de imagen inválido. Solo se permite logo o banner hero.'],
  ['invalid image format', 'Formato de imagen no permitido o archivo corrupto. Usa únicamente PNG o JPEG válido.'],
  ['image dimensions exceed', 'La imagen excede las dimensiones máximas permitidas (4096 × 4096 px).'],
  ['image file exceeds maximum', 'La imagen supera el límite máximo de 2 MB.'],
  ['invalid coupon code', 'El código debe tener entre 3 y 32 caracteres (solo letras, números, guiones o guion bajo).'],
  ['expires_at must be after starts_at', 'La fecha de vencimiento debe ser posterior a la fecha de inicio.'],
  ['stamps goal', 'La meta de sellos debe ser al menos 1.'],
  ['order amount must be greater', 'Ingresa el monto de la compra (mayor a 0) para calcular el descuento.'],
];

/**
 * Traduce cualquier error técnico del backend o de red a un mensaje claro y útil en español.
 */
export function friendlyErrorMessage(err: unknown, fallback = 'Ocurrió un error inesperado. Intenta nuevamente.'): string {
  if (err instanceof ApiError) {
    if (err.code === 'VALIDATION_ERROR') {
      const lower = err.message.toLowerCase();
      for (const [needle, spanish] of VALIDATION_HINTS) {
        if (lower.includes(needle.toLowerCase())) {
          return spanish;
        }
      }
      return 'Algunos campos no son válidos. Revisa la información e intenta de nuevo.';
    }
    return ERROR_MESSAGES[err.code] ?? fallback;
  }
  if (err instanceof TypeError) {
    return 'No se pudo conectar con el servidor. Verifica tu conexión a internet e intenta de nuevo.';
  }
  return fallback;
}
