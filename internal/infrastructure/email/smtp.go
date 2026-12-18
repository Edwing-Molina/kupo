// Package email implementa adaptadores de envío de correos transaccionales (SMTP y log de desarrollo).
package email

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
)

// SMTPConfig agrupa los parámetros de conexión a un servidor SMTP estándar (Gmail, Brevo, Mailgun, etc.).
type SMTPConfig struct {
	Host string
	Port string
	User string
	Pass string
	From string
}

// SMTPSender envía correos mediante el protocolo SMTP estándar (net/smtp).
type SMTPSender struct {
	cfg SMTPConfig
}

// NewSMTPSender construye un adaptador SMTP.
func NewSMTPSender(cfg SMTPConfig) *SMTPSender {
	return &SMTPSender{cfg: cfg}
}

// SendPasswordReset envía el correo con el enlace de recuperación de contraseña.
func (s *SMTPSender) SendPasswordReset(_ context.Context, toEmail, resetURL string) error {
	addr := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	from := s.cfg.From
	if from == "" {
		from = s.cfg.User
	}

	subject := "Recupera tu contraseña de Kupo"
	body := fmt.Sprintf(
		"Hola,\r\n\r\nRecibimos una solicitud para restablecer tu contraseña en Kupo.\r\n\r\n"+
			"Abre el siguiente enlace para elegir una nueva contraseña (válido por 30 minutos):\r\n%s\r\n\r\n"+
			"Si no solicitaste este cambio, puedes ignorar este correo de forma segura.\r\n\r\n"+
			"— Equipo Kupo\r\n",
		resetURL,
	)

	msg := strings.Join([]string{
		fmt.Sprintf("From: Kupo <%s>", from),
		fmt.Sprintf("To: %s", toEmail),
		fmt.Sprintf("Subject: %s", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=\"UTF-8\"",
		"",
		body,
	}, "\r\n")

	var auth smtp.Auth
	if s.cfg.User != "" {
		auth = smtp.PlainAuth("", s.cfg.User, s.cfg.Pass, s.cfg.Host)
	}

	if err := smtp.SendMail(addr, auth, from, []string{toEmail}, []byte(msg)); err != nil {
		return fmt.Errorf("smtp send mail: %w", err)
	}
	return nil
}

// LogSender es el adaptador de respaldo para desarrollo cuando SMTP no está configurado.
type LogSender struct {
	logger *slog.Logger
}

// NewLogSender construye un adaptador que registra el enlace de recuperación en logs estructurados.
func NewLogSender(logger *slog.Logger) *LogSender {
	return &LogSender{logger: logger}
}

// SendPasswordReset registra el enlace de recuperación sin enviar un correo real.
func (s *LogSender) SendPasswordReset(_ context.Context, toEmail, resetURL string) error {
	if s.logger != nil {
		s.logger.Info("password reset email (dev log fallback)", "to", toEmail, "reset_url", resetURL)
	}
	return nil
}
