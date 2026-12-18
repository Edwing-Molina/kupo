package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	appauth "cupones-app/internal/application/auth"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/customer"
)

type fakeResetStore struct {
	tokens map[string]*appauth.PasswordResetToken
}

func newFakeResetStore() *fakeResetStore {
	return &fakeResetStore{tokens: map[string]*appauth.PasswordResetToken{}}
}

func (s *fakeResetStore) CreateResetToken(_ context.Context, t appauth.PasswordResetToken) error {
	cp := t
	s.tokens[t.TokenHash] = &cp
	return nil
}

func (s *fakeResetStore) ConsumeResetToken(_ context.Context, tokenHash string, now time.Time) (*appauth.PasswordResetToken, error) {
	t, ok := s.tokens[tokenHash]
	if !ok || t.UsedAt != nil || !t.ExpiresAt.After(now) {
		return nil, appauth.ErrInvalidResetToken
	}
	used := now
	t.UsedAt = &used
	cp := *t
	return &cp, nil
}

func (s *fakeResetStore) InvalidateResetTokensForUser(_ context.Context, userID, userType string, now time.Time) error {
	for _, t := range s.tokens {
		if t.UserID == userID && t.UserType == userType && t.UsedAt == nil {
			used := now
			t.UsedAt = &used
		}
	}
	return nil
}

type fakeMailer struct {
	sentTo  string
	sentURL string
	err     error
}

func (m *fakeMailer) SendPasswordReset(_ context.Context, toEmail, resetURL string) error {
	if m.err != nil {
		return m.err
	}
	m.sentTo = toEmail
	m.sentURL = resetURL
	return nil
}

type fakeResetStaffRepo struct {
	byEmail map[string]*domainauth.StaffUser
	updated map[string]string
}

func (r *fakeResetStaffRepo) GetByEmail(_ context.Context, email string) (*domainauth.StaffUser, error) {
	st, ok := r.byEmail[email]
	if !ok {
		return nil, appauth.ErrStaffNotFound
	}
	return st, nil
}

func (r *fakeResetStaffRepo) UpdatePasswordHash(_ context.Context, staffID, passwordHash string) error {
	r.updated[staffID] = passwordHash
	return nil
}

type fakeResetCustomerRepo struct {
	byEmail map[string]*customer.Customer
	updated map[string]string
}

func (r *fakeResetCustomerRepo) GetByEmail(_ context.Context, email string) (*customer.Customer, error) {
	c, ok := r.byEmail[email]
	if !ok {
		return nil, customer.ErrCustomerNotFound
	}
	return c, nil
}

func (r *fakeResetCustomerRepo) UpdatePasswordHash(_ context.Context, customerID, passwordHash string) error {
	r.updated[customerID] = passwordHash
	return nil
}

type fakeResetTokGen struct{}

func (fakeResetTokGen) NewRefreshToken() (string, string, error) {
	return "raw-reset-token-123", "hash:raw-reset-token-123", nil
}

func (fakeResetTokGen) HashToken(raw string) string { return "hash:" + raw }

type fakeResetRefreshStore struct {
	revokedUsers []string
}

func (r *fakeResetRefreshStore) CreateToken(_ context.Context, _ appauth.StoredRefreshToken) error {
	return nil
}

func (r *fakeResetRefreshStore) GetTokenByHash(_ context.Context, _ string) (*appauth.StoredRefreshToken, error) {
	return nil, domainauth.ErrUnauthorized
}

func (r *fakeResetRefreshStore) GetTokenByHashForUpdate(_ context.Context, _ string) (*appauth.StoredRefreshToken, error) {
	return nil, domainauth.ErrUnauthorized
}

func (r *fakeResetRefreshStore) RevokeByID(_ context.Context, _ string, _ time.Time) error {
	return nil
}

func (r *fakeResetRefreshStore) RevokeAllForUser(_ context.Context, userID, userType string) error {
	r.revokedUsers = append(r.revokedUsers, userType+":"+userID)
	return nil
}

type fakeResetIDs struct{ n int }

func (g *fakeResetIDs) NewID() (string, error) {
	g.n++
	return "id-1", nil
}

func TestPasswordReset_RequestAndConsume_Staff(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	staffRepo := &fakeResetStaffRepo{
		byEmail: map[string]*domainauth.StaffUser{
			"admin@cafe.com": {ID: "staff-1", Email: "admin@cafe.com", Status: domainauth.StaffStatusActive},
		},
		updated: map[string]string{},
	}
	custRepo := &fakeResetCustomerRepo{byEmail: map[string]*customer.Customer{}, updated: map[string]string{}}
	resetStore := newFakeResetStore()
	refreshRepo := &fakeResetRefreshStore{}
	mailer := &fakeMailer{}

	svc := appauth.NewPasswordResetService(
		fakeTx{},
		staffRepo,
		custRepo,
		resetStore,
		refreshRepo,
		fakeHasher{},
		fakeResetTokGen{},
		mailer,
		fakeClock{now: now},
		&fakeResetIDs{},
		"https://kupo.pages.dev",
	)

	if err := svc.RequestReset(context.Background(), "admin@cafe.com"); err != nil {
		t.Fatalf("RequestReset: %v", err)
	}
	if mailer.sentTo != "admin@cafe.com" {
		t.Fatalf("sentTo = %q, want admin@cafe.com", mailer.sentTo)
	}
	if !strings.HasPrefix(mailer.sentURL, "https://kupo.pages.dev/reset-password?token=") {
		t.Fatalf("unexpected reset URL: %q", mailer.sentURL)
	}

	if err := svc.ResetPassword(context.Background(), "raw-reset-token-123", "newsecret123"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if staffRepo.updated["staff-1"] != "hashed:newsecret123" {
		t.Fatalf("updated hash = %q", staffRepo.updated["staff-1"])
	}

	// Second use of the same token must fail
	if err := svc.ResetPassword(context.Background(), "raw-reset-token-123", "anotherpass123"); !errors.Is(err, appauth.ErrInvalidResetToken) {
		t.Fatalf("expected ErrInvalidResetToken on reuse, got %v", err)
	}
}

func TestPasswordReset_UnknownEmail_DoesNotLeak(t *testing.T) {
	t.Parallel()

	mailer := &fakeMailer{}
	svc := appauth.NewPasswordResetService(
		fakeTx{},
		&fakeResetStaffRepo{byEmail: map[string]*domainauth.StaffUser{}, updated: map[string]string{}},
		&fakeResetCustomerRepo{byEmail: map[string]*customer.Customer{}, updated: map[string]string{}},
		newFakeResetStore(),
		&fakeResetRefreshStore{},
		fakeHasher{},
		fakeResetTokGen{},
		mailer,
		fakeClock{now: time.Now().UTC()},
		&fakeResetIDs{},
		"https://kupo.pages.dev",
	)

	if err := svc.RequestReset(context.Background(), "nobody@example.com"); err != nil {
		t.Fatalf("expected nil for unknown email, got %v", err)
	}
	if mailer.sentTo != "" {
		t.Fatalf("expected no email sent, got %q", mailer.sentTo)
	}
	if err := svc.RequestReset(context.Background(), "not-an-email"); !errors.Is(err, domainauth.ErrInvalidEmail) {
		t.Fatalf("expected ErrInvalidEmail, got %v", err)
	}
}
