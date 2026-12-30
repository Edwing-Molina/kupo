// Package email implementa adaptadores de envío de correos transaccionales (SMTP con TLS 1.2+ y log de desarrollo).
package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"time"
)

const defaultSMTPTimeout = 5 * time.Second

// ErrInvalidHeaderValue indica presencia de caracteres CR/LF prohibidos en cabeceras SMTP.
var ErrInvalidHeaderValue = errors.New("invalid smtp header value")

// SMTPConfig agrupa los parámetros de conexión a un servidor SMTP estándar (Gmail, Brevo, Mailgun, etc.).
type SMTPConfig struct {
	Host    string
	Port    string
	User    string
	Pass    string
	From    string
	Timeout time.Duration
}

// SMTPSender envía correos mediante SMTP con net.Dialer, timeout por contexto y STARTTLS obligatorio (ADR 0006).
type SMTPSender struct {
	cfg SMTPConfig
}

// NewSMTPSender construye un adaptador SMTP endurecido.
func NewSMTPSender(cfg SMTPConfig) *SMTPSender {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultSMTPTimeout
	}
	return &SMTPSender{cfg: cfg}
}

// SendPasswordReset envía el correo con el enlace de recuperación de contraseña respetando ctx y TLS >= 1.2.
func (s *SMTPSender) SendPasswordReset(ctx context.Context, toEmail, resetURL string) error {
	from := strings.TrimSpace(s.cfg.From)
	if from == "" {
		from = strings.TrimSpace(s.cfg.User)
	}
	to := strings.TrimSpace(toEmail)
	if hasCRLF(from) || hasCRLF(to) || hasCRLF(s.cfg.Host) {
		return ErrInvalidHeaderValue
	}

	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.cfg.Timeout)
		defer cancel()
		deadline, _ = ctx.Deadline()
	}

	addr := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	tlsCfg := &tls.Config{
		ServerName: s.cfg.Host,
		MinVersion: tls.VersionTLS12,
	}

	var (
		conn net.Conn
		err  error
	)
	dialer := &net.Dialer{Timeout: s.cfg.Timeout}
	if s.cfg.Port == "465" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("smtp set deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("smtp new client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if s.cfg.Port != "465" {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			return errors.New("smtp server does not support STARTTLS")
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}

	if s.cfg.User != "" {
		auth := smtp.PlainAuth("", s.cfg.User, s.cfg.Pass, s.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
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
		fmt.Sprintf("To: %s", to),
		fmt.Sprintf("Subject: %s", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=\"UTF-8\"",
		"",
		body,
	}, "\r\n")

	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write body: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	_ = client.Quit()
	return nil
}

func hasCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

// LogSender es el adaptador de respaldo exclusivo para desarrollo (prohibido en ENV=production por ADR 0006).
type LogSender struct {
	logger *slog.Logger
}

// NewLogSender construye un adaptador que registra el enlace de recuperación en logs de desarrollo.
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
