package email_test

import (
	"context"
	"errors"
	"testing"
	"time"

	infraemail "cupones-app/internal/infrastructure/email"
)

func TestSMTPSender_RejectsCRLFInjection(t *testing.T) {
	t.Parallel()

	s := infraemail.NewSMTPSender(infraemail.SMTPConfig{
		Host: "smtp.example.com",
		Port: "587",
		From: "noreply@kupo.mx",
	})
	if err := s.SendPasswordReset(context.Background(), "victim@example.com\r\nBcc: evil@attacker.com", "https://kupo.mx/reset"); !errors.Is(err, infraemail.ErrInvalidHeaderValue) {
		t.Fatalf("expected ErrInvalidHeaderValue for CRLF in recipient, got %v", err)
	}

	sBadFrom := infraemail.NewSMTPSender(infraemail.SMTPConfig{
		Host: "smtp.example.com",
		Port: "587",
		From: "noreply@kupo.mx\nX-Evil: 1",
	})
	if err := sBadFrom.SendPasswordReset(context.Background(), "user@example.com", "https://kupo.mx/reset"); !errors.Is(err, infraemail.ErrInvalidHeaderValue) {
		t.Fatalf("expected ErrInvalidHeaderValue for CRLF in from, got %v", err)
	}
}

func TestSMTPSender_RespectsContextCancel(t *testing.T) {
	t.Parallel()

	s := infraemail.NewSMTPSender(infraemail.SMTPConfig{
		Host:    "127.0.0.1",
		Port:    "1",
		From:    "noreply@kupo.mx",
		Timeout: 100 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := s.SendPasswordReset(ctx, "user@example.com", "https://kupo.mx/reset"); err == nil {
		t.Fatal("expected error when context is already canceled")
	}
}
