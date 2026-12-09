package auth_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	appauth "cupones-app/internal/application/auth"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"
)

type fakeStaffLookup struct {
	items map[string]*domainauth.StaffUser
}

func (f *fakeStaffLookup) GetByEmail(_ context.Context, email string) (*domainauth.StaffUser, error) {
	for _, u := range f.items {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, appauth.ErrStaffNotFound
}

func (f *fakeStaffLookup) GetByIDGlobal(_ context.Context, id string) (*domainauth.StaffUser, error) {
	u, ok := f.items[id]
	if !ok {
		return nil, appauth.ErrStaffNotFound
	}
	return u, nil
}

type fakeCustomerLookup struct{ items map[string]*customer.Customer }

func (f *fakeCustomerLookup) GetByEmail(_ context.Context, email string) (*customer.Customer, error) {
	for _, c := range f.items {
		if c.Email == email {
			return c, nil
		}
	}
	return nil, customer.ErrCustomerNotFound
}

func (f *fakeCustomerLookup) GetByPhone(_ context.Context, phone vo.Phone) (*customer.Customer, error) {
	for _, c := range f.items {
		if c.Phone == phone {
			return c, nil
		}
	}
	return nil, customer.ErrCustomerNotFound
}

func (f *fakeCustomerLookup) GetByID(_ context.Context, id string) (*customer.Customer, error) {
	c, ok := f.items[id]
	if !ok {
		return nil, customer.ErrCustomerNotFound
	}
	return c, nil
}

type memTokenStore struct {
	byHash map[string]*appauth.StoredRefreshToken
	byID   map[string]*appauth.StoredRefreshToken
}

func newMemTokenStore() *memTokenStore {
	return &memTokenStore{
		byHash: map[string]*appauth.StoredRefreshToken{},
		byID:   map[string]*appauth.StoredRefreshToken{},
	}
}

func (m *memTokenStore) CreateToken(_ context.Context, t appauth.StoredRefreshToken) error {
	cp := t
	m.byHash[t.TokenHash] = &cp
	m.byID[t.ID] = &cp
	return nil
}

func (m *memTokenStore) GetTokenByHash(_ context.Context, hash string) (*appauth.StoredRefreshToken, error) {
	t, ok := m.byHash[hash]
	if !ok {
		return nil, domainauth.ErrUnauthorized
	}
	cp := *t
	return &cp, nil
}

func (m *memTokenStore) GetTokenByHashForUpdate(ctx context.Context, hash string) (*appauth.StoredRefreshToken, error) {
	return m.GetTokenByHash(ctx, hash)
}

func (m *memTokenStore) RevokeByID(_ context.Context, id string, at time.Time) error {
	if t, ok := m.byID[id]; ok {
		ts := at
		t.RevokedAt = &ts
	}
	return nil
}

func (m *memTokenStore) RevokeAllForUser(_ context.Context, userID, userType string) error {
	now := time.Now().UTC()
	for _, t := range m.byID {
		if t.UserID == userID && t.UserType == userType && t.RevokedAt == nil {
			ts := now
			t.RevokedAt = &ts
		}
	}
	return nil
}

type fakeSigner struct{ seq int }

func (f *fakeSigner) SignAccessToken(c domainauth.Claims, _ time.Time) (string, error) {
	return fmt.Sprintf("jwt:%s:%s:%s", c.UserID, c.Role, c.BusinessID), nil
}

func (f *fakeSigner) NewRefreshToken() (string, string, error) {
	f.seq++
	raw := fmt.Sprintf("ref-%d", f.seq)
	return raw, "hash:" + raw, nil
}

func (f *fakeSigner) HashToken(raw string) string { return "hash:" + raw }

func TestSessionLoginRefreshReuseDetectionAndLogout(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	staffUser, _ := domainauth.NewStaffUser("stf-1", "biz-1", "Ana", "ana@kupo.mx", "hashed:pass1234", domainauth.RoleReception, now)
	custUser, _ := customer.New("cus-1", "Carlos", "+529991112233", "carlos@kupo.mx", "hashed:cust1234", "qr-1", now)

	staffStore := &fakeStaffLookup{items: map[string]*domainauth.StaffUser{staffUser.ID: staffUser}}
	custStore := &fakeCustomerLookup{items: map[string]*customer.Customer{custUser.ID: custUser}}
	tokStore := newMemTokenStore()

	svc := appauth.NewSessionService(
		fakeTx{}, staffStore, custStore, tokStore, fakeHasher{}, &fakeSigner{},
		fakeClock{now: now}, &seqIDGen{}, 7*24*time.Hour,
	)
	ctx := context.Background()

	// Staff login happy path + wrong password
	if _, err := svc.LoginStaff(ctx, "ana@kupo.mx", "wrong"); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("wrong pw err = %v, want ErrUnauthorized", err)
	}
	sess1, err := svc.LoginStaff(ctx, "ana@kupo.mx", "pass1234")
	if err != nil || sess1.AccessToken == "" || sess1.RefreshToken == "" {
		t.Fatalf("LoginStaff got=%+v err=%v", sess1, err)
	}

	// Refresh rotates token
	sess2, err := svc.Refresh(ctx, sess1.RefreshToken)
	if err != nil || sess2.RefreshToken == sess1.RefreshToken {
		t.Fatalf("Refresh got=%+v err=%v", sess2, err)
	}

	// Reuse of revoked sess1.RefreshToken must fail AND revoke sess2.RefreshToken!
	if _, err := svc.Refresh(ctx, sess1.RefreshToken); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("reused refresh err = %v, want ErrUnauthorized", err)
	}
	if _, err := svc.Refresh(ctx, sess2.RefreshToken); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("sess2 should be revoked after reuse detection, got err=%v", err)
	}

	// Customer login by phone AND by email + logout
	cSessPhone, err := svc.LoginCustomer(ctx, "+52 999 111 2233", "cust1234")
	if err != nil || cSessPhone.Claims.Role != domainauth.RoleCustomer {
		t.Fatalf("LoginCustomer phone got=%+v err=%v", cSessPhone, err)
	}
	cSessEmail, err := svc.LoginCustomer(ctx, "carlos@kupo.mx", "cust1234")
	if err != nil || cSessEmail.Claims.UserID != custUser.ID {
		t.Fatalf("LoginCustomer email got=%+v err=%v", cSessEmail, err)
	}
	if err := svc.Logout(ctx, cSessEmail.RefreshToken); err != nil {
		t.Fatalf("Logout err: %v", err)
	}
	if _, err := svc.Refresh(ctx, cSessEmail.RefreshToken); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized after logout, got %v", err)
	}

	// Inactive staff cannot login
	staffUser.Deactivate()
	if _, err := svc.LoginStaff(ctx, "ana@kupo.mx", "pass1234"); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("inactive staff login err = %v, want ErrUnauthorized", err)
	}
}
