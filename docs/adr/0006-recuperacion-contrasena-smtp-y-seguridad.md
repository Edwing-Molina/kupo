# 0006. Recuperación de Contraseña por Correo Electrónico (SMTP) y Endurecimiento Anti-Enumeración

- **Estado:** Aceptado
- **Fecha:** 2026-12-28

## Contexto
En `v1.2.0` se incorporó la recuperación de contraseña por correo electrónico (`RF13`) para cuentas de personal (`ADMIN`, `RECEPTION` activa) y clientes (`CUSTOMER`). La auditoría de Fase 1 sobre el ERS `v2.0` identificó 4 brechas en la implementación inicial que deben formalizarse y corregirse para garantizar cumplimiento estricto de `RNF03`, `RNF05` y `RNF11`:
1. `LogSender` se habilitaba siempre que `SMTP_HOST == ""` sin verificar `ENV != "production"`, arriesgando la exposición de `reset_url` con el token en claro en logs de producción.
2. `smtp.SendMail` ignoraba `context.Context` sin timeout de conexión/escritura, y propagaba errores SMTP como `500` creando un oráculo de existencia de correo frente a `200 OK`.
3. `ResetPassword` validaba únicamente longitud mínima (`>= 8`) sin cota superior (`<= 128` bytes), asimétrico respecto a `RF01`/`RF03`/`RF04` (riesgo de DoS en Argon2id).
4. Si un mismo correo existía como `staff_users` en estado `INACTIVE` y como `customers`, el flujo retornaba sin evaluar la cuenta de cliente.

## Decisión

### 1. Modelo de Persistencia (`migrations/00002_password_reset_tokens.sql`)
- Tabla `password_reset_tokens`: `id (UUID PK)`, `user_id (UUID)`, `user_type ('STAFF' | 'CUSTOMER')`, `token_hash (TEXT UNIQUE — SHA-256 hex)`, `expires_at (TIMESTAMPTZ)`, `used_at (TIMESTAMPTZ NULL)`, `created_at (TIMESTAMPTZ)`.
- Índice parcial: `(user_id, user_type) WHERE used_at IS NULL`.
- Vigencia fija de **30 minutos UTC** (`PasswordResetTTL = 30 * time.Minute`).

### 2. Reglas de Seguridad y Resolución de Cuenta (`RF13`)
- **Fail-closed en producción (`ENV=production`):** Si `SMTP_HOST` está vacío, `PasswordResetService` no se inicializa (`nil`) y los endpoints `POST /api/v1/auth/forgot-password` y `POST /api/v1/auth/reset-password` responden `503 UNAVAILABLE`. El adaptador `LogSender` se permite **únicamente** cuando `ENV != "production"`.
- **Resolución de cuenta sin bloqueo por staff inactivo:** Se busca primero en `staff_users` (comparación insensible a mayúsculas con `TRIM`) y se elige únicamente si `status == 'ACTIVE'`; si no existe staff activo, se evalúa `customers` por correo.
- **Anti-enumeración y resiliencia SMTP:**
  - `SMTPSender` utiliza `net.Dialer` con `DialContext` y `SetDeadline` derivados de un `context.WithTimeout` estricto (**5 segundos**), negociando obligatoriamente `STARTTLS` con `&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}` antes de invocar `client.Auth(...)` (o TLS implícito con `tls.Dialer` cuando `SMTP_PORT == "465"`), validando además ausencia de `\r`/`\n` en destinatario y `SMTP_FROM` (anti-header injection).
  - Si el envío SMTP falla tras persistir el token en PostgreSQL, el servicio registra el error técnico en `log/slog` **sin incluir `reset_url` ni token** y responde `200 OK` uniforme al cliente.
- **Política de contraseña:** `len(newPassword) >= 8 && len(newPassword) <= 128` bytes (`400 WEAK_PASSWORD` fuera de rango).
- **Atomicidad de consumo y revocación:** `ResetPassword` ejecuta en una sola transacción `ConsumeResetToken` (`UPDATE ... WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING ...`), actualiza el hash Argon2id y revoca todos los `refresh_tokens` activos del usuario (`RevokeAllForUser`). Los access JWT de vida corta expiran en ≤ 15 min según [ADR 0003](./0003-autenticacion-jwt-cookies-y-multitenancy.md).
- **Frontend (`/reset-password`):** Captura el `token` en estado React al montar el componente, limpia inmediatamente la query string mediante `window.history.replaceState({}, "", "/reset-password")` y opera con cabecera `Referrer-Policy: no-referrer`.

## Alternativas Consideradas
1. **Mantener `LogSender` en todos los entornos:** Rechazado; viola `RNF03` y expone tokens de recuperación en Cloud Logging ante un error de configuración en Cloud Run.
2. **Adoptar un SDK externo de correo (SendGrid/Resend):** Rechazado; `net/smtp` con `net.Dialer` y `crypto/tls` (STARTTLS) mantiene portabilidad total con cualquier proveedor SMTP estándar (Gmail, Brevo, Mailgun, SES) con cero dependencias nuevas.

## Consecuencias
- **Positivas:** Elimina fuga de tokens en producción, cierra oráculo de existencia por fallo SMTP, previene bloqueos de goroutines por timeouts de red y homogeneiza la política de contraseñas (`8..128` bytes).
- **Trade-offs:** Requiere configurar `SMTP_HOST` en entornos `ENV=production` para habilitar la recuperación de contraseña (comportamiento explícito y seguro fail-closed).
