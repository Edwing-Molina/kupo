package customer_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	appcustomer "cupones-app/internal/application/customer"
	domaincustomer "cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"
)

type fakeTx struct{}

func (fakeTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type seqID struct{ n int }

func (g *seqID) NewID() (string, error) {
	g.n++
	return fmt.Sprintf("uid-%d", g.n), nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(pw string) (string, error) { return "h:" + pw, nil }

type memRepo struct {
	byQR    map[string]*domaincustomer.Customer
	byPhone map[vo.Phone]*domaincustomer.Customer
}

func (r *memRepo) Create(_ context.Context, c *domaincustomer.Customer) error {
	if _, exists := r.byPhone[c.Phone]; exists {
		return domaincustomer.ErrPhoneAlreadyExists
	}
	r.byQR[c.QRToken] = c
	r.byPhone[c.Phone] = c
	return nil
}

func (r *memRepo) GetByQRToken(_ context.Context, qr string) (*domaincustomer.Customer, error) {
	c, ok := r.byQR[qr]
	if !ok {
		return nil, domaincustomer.ErrCustomerNotFound
	}
	return c, nil
}

func (r *memRepo) GetByPhone(_ context.Context, phone vo.Phone) (*domaincustomer.Customer, error) {
	c, ok := r.byPhone[phone]
	if !ok {
		return nil, domaincustomer.ErrCustomerNotFound
	}
	return c, nil
}

type fakeLinker struct{ links map[string]bool }

func (l *fakeLinker) LinkCustomer(_ context.Context, businessID, customerID string) error {
	l.links[businessID+":"+customerID] = true
	return nil
}

func TestCustomerRegisterAndLookup(t *testing.T) {
	t.Parallel()

	repo := &memRepo{
		byQR:    map[string]*domaincustomer.Customer{},
		byPhone: map[vo.Phone]*domaincustomer.Customer{},
	}
	linker := &fakeLinker{links: map[string]bool{}}
	svc := appcustomer.NewService(
		fakeTx{}, repo, linker, fakeHasher{},
		fakeClock{now: time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)},
		&seqID{},
	)
	ctx := context.Background()

	// Weak password
	if _, err := svc.Register(ctx, appcustomer.RegisterInput{
		Name: "Ana", Phone: "+529991112233", Password: "123",
	}); !errors.Is(err, appcustomer.ErrWeakPassword) {
		t.Fatalf("err = %v, want ErrWeakPassword", err)
	}

	// Register from reception desk links to business
	c, err := svc.Register(ctx, appcustomer.RegisterInput{
		Name:       "Carlos",
		Phone:      "+52 (999) 111-2233",
		Email:      "carlos@example.com",
		Password:   "strongpass123",
		BusinessID: "biz-1",
	})
	if err != nil {
		t.Fatalf("Register err: %v", err)
	}
	if !linker.links["biz-1:"+c.ID] {
		t.Fatalf("expected customer linked to biz-1")
	}

	// Duplicate phone rejected
	if _, err := svc.Register(ctx, appcustomer.RegisterInput{
		Name: "Otro", Phone: "+529991112233", Password: "strongpass123",
	}); !errors.Is(err, domaincustomer.ErrPhoneAlreadyExists) {
		t.Fatalf("err = %v, want ErrPhoneAlreadyExists", err)
	}

	// Lookup by QR
	foundByQR, err := svc.Lookup(ctx, c.QRToken, "")
	if err != nil || foundByQR.ID != c.ID {
		t.Fatalf("Lookup by QR got=%+v err=%v", foundByQR, err)
	}

	// Lookup by formatted phone
	foundByPhone, err := svc.Lookup(ctx, "", "+52 999 111 2233")
	if err != nil || foundByPhone.ID != c.ID {
		t.Fatalf("Lookup by phone got=%+v err=%v", foundByPhone, err)
	}

	// Lookup invalid phone
	if _, err := svc.Lookup(ctx, "", "not-a-phone"); !errors.Is(err, vo.ErrInvalidPhone) {
		t.Fatalf("err = %v, want ErrInvalidPhone", err)
	}

	// Self-service registration without BusinessID does not link any business
	self, err := svc.Register(ctx, appcustomer.RegisterInput{
		Name: "Lucía", Phone: "+529992223344", Password: "strongpass123",
	})
	if err != nil || self.QRToken == "" {
		t.Fatalf("self Register got=%+v err=%v", self, err)
	}
	if _, err := svc.Lookup(ctx, "missing-qr", ""); !errors.Is(err, domaincustomer.ErrCustomerNotFound) {
		t.Fatalf("err = %v, want ErrCustomerNotFound", err)
	}
}
