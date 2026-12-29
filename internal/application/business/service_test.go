package business_test

import (
	"context"
	"errors"
	"testing"
	"time"

	appbusiness "cupones-app/internal/application/business"
	domainbusiness "cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

type fakeBizRepo struct {
	items     map[string]*domainbusiness.Business
	updateErr error
}

func (f *fakeBizRepo) GetByID(_ context.Context, id string) (*domainbusiness.Business, error) {
	b, ok := f.items[id]
	if !ok {
		return nil, domainbusiness.ErrBusinessNotFound
	}
	cp := *b
	return &cp, nil
}

func (f *fakeBizRepo) UpdateProfile(_ context.Context, b *domainbusiness.Business) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	cp := *b
	f.items[b.ID] = &cp
	return nil
}

type fakeNotifier struct {
	bizID           string
	updateClassOnly bool
	calls           int
}

func (f *fakeNotifier) NotifyBusinessPassesChanged(businessID string, updateClassOnly bool) {
	f.bizID = businessID
	f.updateClassOnly = updateClassOnly
	f.calls++
}

func ptrF(v float64) *float64 { return &v }

func TestProfileService_UpdateAndGet(t *testing.T) {
	t.Parallel()

	biz, err := domainbusiness.New("biz-1", "Café Kupo", "MXN", "America/Merida", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	biz.BrandColor = ""
	repo := &fakeBizRepo{items: map[string]*domainbusiness.Business{"biz-1": biz}}
	notifier := &fakeNotifier{}
	svc := appbusiness.NewProfileService(repo, notifier)

	got, err := svc.GetProfile(context.Background(), "biz-1")
	if err != nil {
		t.Fatalf("get profile err: %v", err)
	}
	if got.BrandColor != vo.DefaultBrandColor() {
		t.Fatalf("expected default brand color, got %q", got.BrandColor)
	}

	updated, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID:   "biz-1",
		Latitude:     ptrF(20.96737),
		Longitude:    ptrF(-89.592586),
		Address:      "Calle 60 #123, Mérida",
		RelevantText: "¡Pasa por tu café!",
		BrandColor:   "#1e293b",
	})
	if err != nil {
		t.Fatalf("update profile err: %v", err)
	}
	if updated.BrandColor != "#1E293B" || updated.Location == nil || updated.Location.Coordinates == nil {
		t.Fatalf("unexpected updated business: %+v", updated)
	}
	if notifier.calls != 1 || notifier.bizID != "biz-1" || !notifier.updateClassOnly {
		t.Fatalf("expected wallet notification with updateClassOnly=true, got %+v", notifier)
	}

	// Clear coordinates & reset brand color.
	cleared, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID: "biz-1",
	})
	if err != nil {
		t.Fatalf("clear profile err: %v", err)
	}
	if cleared.Location != nil || cleared.BrandColor != vo.DefaultBrandColor() {
		t.Fatalf("expected cleared location and default color, got %+v", cleared)
	}

	// Validation & not found errors.
	if _, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID: "biz-1",
		Latitude:   ptrF(91.0),
		Longitude:  ptrF(0.0),
	}); !errors.Is(err, vo.ErrInvalidCoordinates) {
		t.Fatalf("expected ErrInvalidCoordinates, got %v", err)
	}

	if _, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID: "biz-1",
		BrandColor: "invalid",
	}); !errors.Is(err, vo.ErrInvalidBrandColor) {
		t.Fatalf("expected ErrInvalidBrandColor, got %v", err)
	}

	if _, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID: "missing",
	}); !errors.Is(err, domainbusiness.ErrBusinessNotFound) {
		t.Fatalf("expected ErrBusinessNotFound, got %v", err)
	}
}
