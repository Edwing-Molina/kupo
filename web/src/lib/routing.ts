import type { Role } from './api.ts';

/** Devuelve la ruta home canónica dentro de la app según el rol autenticado. */
export function homePathForRole(role: Role): string {
  switch (role) {
    case 'ADMIN':
      return '/admin';
    case 'RECEPTION':
      return '/reception';
    case 'CUSTOMER':
      return '/app';
  }
}

/**
 * RF21: En rutas de invitado (/, /login, /register/*, /forgot-password),
 * redirige al home del rol si existe una sesión activa.
 */
export function resolveGuestRedirect(role: Role | null): string | null {
  if (!role) return null;
  return homePathForRole(role);
}

/**
 * RF21: Permite abrir /reset-password incluso con una sesión activa únicamente si
 * la ruta fue cargada con ?token=<no-vacío> (latcheado al montar). Si no trajo token
 * y existe sesión activa, redirige al home del rol.
 */
export function resolveResetPasswordRedirect(role: Role | null, hadInitialToken: boolean): string | null {
  if (hadInitialToken) return null;
  if (!role) return null;
  return homePathForRole(role);
}

/**
 * RF21: Cualquier ruta inexistente (*) redirige al home del rol si existe sesión
 * activa, o a la raíz pública (/) si no está autenticado.
 */
export function resolveWildcardRedirect(role: Role | null): string {
  return role ? homePathForRole(role) : '/';
}

/** Evalúa si la cadena query contiene un parámetro token no vacío. */
export function hasNonEmptyResetToken(search: string): boolean {
  const token = new URLSearchParams(search).get('token');
  return Boolean(token && token.trim().length > 0);
}
