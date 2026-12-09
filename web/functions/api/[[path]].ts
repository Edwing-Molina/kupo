interface Env {
  API_URL?: string;
  VITE_API_URL?: string;
}

interface PagesFunctionContext {
  request: Request;
  env: Env;
}

const METHODS_WITHOUT_BODY = new Set(['GET', 'HEAD']);

/**
 * Proxy same-origin de Cloudflare Pages Functions para `/api/*` hacia Google Cloud Run.
 * Permite que las cookies HttpOnly + SameSite=Lax funcionen en el mismo dominio que el frontend.
 */
export async function onRequest(context: PagesFunctionContext): Promise<Response> {
  const rawBase = (context.env.API_URL ?? context.env.VITE_API_URL ?? '').trim();
  if (!rawBase) {
    return new Response(
      JSON.stringify({
        error: {
          code: 'PROXY_MISCONFIGURED',
          message: 'API_URL environment variable is not configured in Cloudflare Pages',
        },
      }),
      {
        status: 500,
        headers: { 'Content-Type': 'application/json; charset=utf-8' },
      },
    );
  }

  const baseURL = rawBase.replace(/\/+$/, '');
  const incomingURL = new URL(context.request.url);
  const targetURL = `${baseURL}${incomingURL.pathname}${incomingURL.search}`;

  const headers = new Headers(context.request.headers);
  // Eliminar Host para que Cloudflare envíe el hostname correcto de Cloud Run (SNI / Host).
  headers.delete('host');

  const init: RequestInit = {
    method: context.request.method,
    headers,
    redirect: 'manual',
  };

  if (!METHODS_WITHOUT_BODY.has(context.request.method.toUpperCase())) {
    init.body = context.request.body;
  }

  const upstream = await fetch(targetURL, init);

  // Preserva todos los headers de respuesta, incluyendo múltiples Set-Cookie (kupo_access y kupo_refresh).
  return new Response(upstream.body, {
    status: upstream.status,
    statusText: upstream.statusText,
    headers: upstream.headers,
  });
}
