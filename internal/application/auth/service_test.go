package auth_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	_ "time/tzdata"

	appauth "cupones-app/internal/application/auth"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
)

type fakeTx struct{}

func (fakeTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type seqIDGen struct{ n int }

func (g *seqIDGen) NewID() (string, error) {
	g.n++
	return fmt.Sprintf("id-%d", g.n), nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(pw string) (string, error)    { return "hashed:" + pw, nil }
func (fakeHasher) Verify(pw, h string) (bool, error) { return h == "hashed:"+pw, nil }

type memBusinessRepo struct{ items map[string]*business.Business }

func (r *memBusinessRepo) Create(_ context.Context, b *business.Business) error {
	r.items[b.ID] = b
	return nil
}

type memStaffRepo struct {
	items   map[string]*domainauth.StaffUser
	byEmail map[string]bool
}

func (r *memStaffRepo) Create(_ context.Context, u *domainauth.StaffUser) error {
	if r.byEmail[u.Email] {
		return appauth.ErrEmailAlreadyExists
	}
	r.items[u.ID] = u
	r.byEmail[u.Email] = true
	return nil
}

func (r *memStaffRepo) GetByID(_ context.Context, businessID, staffID string) (*domainauth.StaffUser, error) {
	u, ok := r.items[staffID]
	if !ok || u.BusinessID != businessID {
		return nil, appauth.ErrStaffNotFound
	}
	cp := *u
	return &cp, nil
}

func (r *memStaffRepo) ListByBusiness(_ context.Context, businessID string) ([]*domainauth.StaffUser, error) {
	var out []*domainauth.StaffUser
	for _, u := range r.items {
		if u.BusinessID == businessID {
			out = append(out, u)
		}
	}
	return out, nil
}

func (r *memStaffRepo) UpdateStatus(_ context.Context, businessID, staffID string, status domainauth.StaffStatus) error {
	u, ok := r.items[staffID]
	if !ok || u.BusinessID != businessID {
		return appauth.ErrStaffNotFound
	}
	u.Status = status
	return nil
}

type fakeRevoker struct{ revoked []string }

func (f *fakeRevoker) RevokeAllForUser(_ context.Context, userID, _ string) error {
	f.revoked = append(f.revoked, userID)
	return nil
}

func TestRegisterBusinessAndManageReception(t *testing.T) {
	t.Parallel()

	bizRepo := &memBusinessRepo{items: map[string]*business.Business{}}
	staffRepo := &memStaffRepo{items: map[string]*domainauth.StaffUser{}, byEmail: map[string]bool{}}
	revoker := &fakeRevoker{}
	svc := appauth.NewService(
		fakeTx{},
		bizRepo,
		staffRepo,
		revoker,
		fakeHasher{},
		fakeClock{now: time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)},
		&seqIDGen{},
	)

	ctx := context.Background()

	// Weak password rejected
	if _, err := svc.RegisterBusiness(ctx, appauth.RegisterBusinessInput{
		BusinessName: "Café", Currency: "MXN", Timezone: "America/Merida",
		AdminName: "Admin", AdminEmail: "a@kupo.mx", Password: "short",
	}); !errors.Is(err, appauth.ErrWeakPassword) {
		t.Fatalf("err = %v, want ErrWeakPassword", err)
	}

	// Happy path RF01
	out, err := svc.RegisterBusiness(ctx, appauth.RegisterBusinessInput{
		BusinessName: "Café Montejo", Currency: "MXN", Timezone: "America/Merida",
		AdminName: "Edwing", AdminEmail: "edwing@kupo.mx", Password: "supersecretpassword",
	})
	if err != nil {
		t.Fatalf("RegisterBusiness err: %v", err)
	}
	if out.Business.ID == "" || out.Admin.Role != domainauth.RoleAdmin {
		t.Fatalf("unexpected output: %+v", out)
	}

	// Create reception RF03
	rec, err := svc.CreateReception(ctx, appauth.CreateReceptionInput{
		BusinessID: out.Business.ID,
		Name:       "Ana Recepción",
		Email:      "ana@kupo.mx",
		Password:   "receptionpass123",
	})
	if err != nil {
		t.Fatalf("CreateReception err: %v", err)
	}
	if rec.Role != domainauth.RoleReception || !rec.IsActive() {
		t.Fatalf("unexpected reception user: %+v", rec)
	}

	// List staff scoped to business
	list, err := svc.ListReception(ctx, out.Business.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListReception got len=%d err=%v, want 2", len(list), err)
	}
	if _, err := svc.ListReception(ctx, " "); !errors.Is(err, domainauth.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for empty businessID, got %v", err)
	}

	// Deactivate reception revokes tokens
	deactivated, err := svc.SetReceptionStatus(ctx, out.Business.ID, rec.ID, false)
	if err != nil || deactivated.IsActive() {
		t.Fatalf("SetReceptionStatus(false) got=%+v err=%v", deactivated, err)
	}
	if len(revoker.revoked) != 1 || revoker.revoked[0] != rec.ID {
		t.Fatalf("expected refresh token revocation for %s, got %+v", rec.ID, revoker.revoked)
	}

	// Cannot deactivate admin via SetReceptionStatus
	if _, err := svc.SetReceptionStatus(ctx, out.Business.ID, out.Admin.ID, false); !errors.Is(err, domainauth.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when toggling admin, got %v", err)
	}

	// Tenant isolation: another business cannot access rec
	if _, err := svc.SetReceptionStatus(ctx, "other-biz", rec.ID, true); !errors.Is(err, appauth.ErrStaffNotFound) {
		t.Fatalf("expected ErrStaffNotFound across tenant boundary, got %v", err)
	}

	// Reactivate reception (no token revocation)
	reactivated, err := svc.SetReceptionStatus(ctx, out.Business.ID, rec.ID, true)
	if err != nil || !reactivated.IsActive() {
		t.Fatalf("SetReceptionStatus(true) got=%+v err=%v", reactivated, err)
	}
	if len(revoker.revoked) != 1 {
		t.Fatalf("reactivating must not revoke tokens, got %+v", revoker.revoked)
	}

	// Duplicate email on RegisterBusiness and CreateReception
	if _, err := svc.RegisterBusiness(ctx, appauth.RegisterBusinessInput{
		BusinessName: "Otro", Currency: "MXN", Timezone: "America/Merida",
		AdminName: "Otro", AdminEmail: "edwing@kupo.mx", Password: "supersecretpassword",
	}); !errors.Is(err, appauth.ErrEmailAlreadyExists) {
		t.Fatalf("err = %v, want ErrEmailAlreadyExists", err)
	}
	if _, err := svc.RegisterBusiness(ctx, appauth.RegisterBusinessInput{
		BusinessName: " ", Currency: "MXN", Timezone: "America/Merida",
		AdminName: "Otro", AdminEmail: "otro@kupo.mx", Password: "supersecretpassword",
	}); !errors.Is(err, business.ErrInvalidBusinessName) {
		t.Fatalf("err = %v, want ErrInvalidBusinessName", err)
	}
	if _, err := svc.CreateReception(ctx, appauth.CreateReceptionInput{
		BusinessID: out.Business.ID, Name: "Weak", Email: "w@kupo.mx", Password: "short",
	}); !errors.Is(err, appauth.ErrWeakPassword) {
		t.Fatalf("err = %v, want ErrWeakPassword", err)
	}
	if _, err := svc.CreateReception(ctx, appauth.CreateReceptionInput{
		BusinessID: out.Business.ID, Name: "Dup", Email: "ana@kupo.mx", Password: "receptionpass123",
	}); !errors.Is(err, appauth.ErrEmailAlreadyExists) {
		t.Fatalf("err = %v, want ErrEmailAlreadyExists", err)
	}
}
