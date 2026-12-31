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

func (f *fakeBizRepo) UpdateAssets(_ context.Context, b *domainbusiness.Business) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	cp := *b
	f.items[b.ID] = &cp
	return nil
}

type fakeAssetStorage struct {
	putKeys     []string
	deletedKeys []string
	putErr      error
}

func (s *fakeAssetStorage) PutObject(_ context.Context, key, _, _ string, _ []byte) (string, error) {
	if s.putErr != nil {
		return "", s.putErr
	}
	s.putKeys = append(s.putKeys, key)
	return "https://pub.r2.dev/" + key, nil
}

func (s *fakeAssetStorage) DeleteObject(_ context.Context, key string) error {
	s.deletedKeys = append(s.deletedKeys, key)
	return nil
}

type fakeImageProcessor struct {
	out appbusiness.ProcessedImage
	err error
}

func (p *fakeImageProcessor) Process(_ context.Context, _ domainbusiness.AssetKind, raw []byte, _ string) (appbusiness.ProcessedImage, error) {
	if p.err != nil {
		return appbusiness.ProcessedImage{}, p.err
	}
	if len(p.out.Data) > 0 {
		return p.out, nil
	}
	return appbusiness.ProcessedImage{Data: raw, ContentType: "image/jpeg", Extension: "jpg"}, nil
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
	if notifier.calls != 1 || notifier.bizID != "biz-1" || notifier.updateClassOnly {
		t.Fatalf("expected wallet notification with updateClassOnly=false when address/maps change, got %+v", notifier)
	}

	// Updating only brand color without changing address or effective maps URL keeps updateClassOnly=true.
	if _, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID:   "biz-1",
		Latitude:     ptrF(20.96737),
		Longitude:    ptrF(-89.592586),
		Address:      "Calle 60 #123, Mérida",
		RelevantText: "¡Nuevo texto!",
		BrandColor:   "#0F766E",
	}); err != nil {
		t.Fatalf("update color-only err: %v", err)
	}
	if !notifier.updateClassOnly {
		t.Fatalf("expected updateClassOnly=true when address/maps unchanged, got %+v", notifier)
	}

	// Setting explicit maps_url triggers LoyaltyObject sync (updateClassOnly=false).
	withURL, err := svc.UpdateProfile(context.Background(), appbusiness.UpdateProfileInput{
		BusinessID:   "biz-1",
		Latitude:     ptrF(20.96737),
		Longitude:    ptrF(-89.592586),
		Address:      "Calle 60 #123, Mérida",
		RelevantText: "¡Nuevo texto!",
		MapsURL:      "https://maps.app.goo.gl/CafeKupo",
		BrandColor:   "#0F766E",
	})
	if err != nil {
		t.Fatalf("update maps_url err: %v", err)
	}
	if withURL.Location == nil || withURL.Location.MapsURL != "https://maps.app.goo.gl/CafeKupo" || notifier.updateClassOnly {
		t.Fatalf("expected saved maps_url and updateClassOnly=false, got loc=%+v notifier=%+v", withURL.Location, notifier)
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

func TestProfileService_UploadDeduplicateReplaceAndDeleteAssets(t *testing.T) {
	t.Parallel()

	biz, _ := domainbusiness.New("biz-1", "Café Kupo", "MXN", "America/Merida", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	repo := &fakeBizRepo{items: map[string]*domainbusiness.Business{"biz-1": biz}}
	notifier := &fakeNotifier{}
	svc := appbusiness.NewProfileService(repo, notifier)

	// Unconfigured storage -> ErrStorageUnavailable (503).
	if svc.StorageEnabled() {
		t.Fatal("expected StorageEnabled=false when dependencies unset")
	}
	if _, err := svc.UploadAsset(context.Background(), "biz-1", "logo", []byte("img1")); !errors.Is(err, appbusiness.ErrStorageUnavailable) {
		t.Fatalf("expected ErrStorageUnavailable, got %v", err)
	}

	store := &fakeAssetStorage{}
	proc := &fakeImageProcessor{}
	svc.SetAssetDependencies(store, proc, nil)

	// Invalid kind -> ErrInvalidAssetKind.
	if _, err := svc.UploadAsset(context.Background(), "biz-1", "avatar", []byte("img1")); !errors.Is(err, domainbusiness.ErrInvalidAssetKind) {
		t.Fatalf("expected ErrInvalidAssetKind, got %v", err)
	}

	// First upload succeeds and notifies Wallet.
	b1, err := svc.UploadAsset(context.Background(), "biz-1", "logo", []byte("img-bytes-1"))
	if err != nil {
		t.Fatalf("upload 1 err: %v", err)
	}
	if b1.LogoURL == "" || len(store.putKeys) != 1 || notifier.calls != 1 {
		t.Fatalf("unexpected upload 1 state: url=%q puts=%v calls=%d", b1.LogoURL, store.putKeys, notifier.calls)
	}
	firstKey := b1.LogoObjectKey

	// Uploading identical image deduplicates (no second PutObject, no DeleteObject).
	if _, err := svc.UploadAsset(context.Background(), "biz-1", "logo", []byte("img-bytes-1")); err != nil {
		t.Fatalf("dedup upload err: %v", err)
	}
	if len(store.putKeys) != 1 || len(store.deletedKeys) != 0 {
		t.Fatalf("expected deduplication without re-put or delete, puts=%v dels=%v", store.putKeys, store.deletedKeys)
	}

	// Replacing with new image uploads new key and deletes previous key.
	b2, err := svc.UploadAsset(context.Background(), "biz-1", "logo", []byte("img-bytes-2"))
	if err != nil {
		t.Fatalf("replace upload err: %v", err)
	}
	if b2.LogoObjectKey == firstKey || len(store.deletedKeys) != 1 || store.deletedKeys[0] != firstKey {
		t.Fatalf("expected old key %q deleted, got dels=%v", firstKey, store.deletedKeys)
	}

	// DeleteAsset clears DB and deletes current object.
	b3, err := svc.DeleteAsset(context.Background(), "biz-1", "logo")
	if err != nil {
		t.Fatalf("delete asset err: %v", err)
	}
	if b3.LogoURL != "" || b3.LogoObjectKey != "" || len(store.deletedKeys) != 2 {
		t.Fatalf("expected cleared asset and delete call, got %+v dels=%v", b3, store.deletedKeys)
	}

	// DeleteAsset when already empty is a clean no-op.
	if _, err := svc.DeleteAsset(context.Background(), "biz-1", "logo"); err != nil {
		t.Fatalf("idempotent delete err: %v", err)
	}
	if len(store.deletedKeys) != 2 {
		t.Fatalf("expected no extra DeleteObject on empty asset, got %v", store.deletedKeys)
	}

	// DeleteAsset with invalid kind -> ErrInvalidAssetKind.
	if _, err := svc.DeleteAsset(context.Background(), "biz-1", "invalid"); !errors.Is(err, domainbusiness.ErrInvalidAssetKind) {
		t.Fatalf("expected ErrInvalidAssetKind on delete, got %v", err)
	}

	// UploadAsset rolls back uploaded object if UpdateAssets fails.
	repo.updateErr = errors.New("db write failed")
	if _, err := svc.UploadAsset(context.Background(), "biz-1", "hero", []byte("hero-img")); err == nil {
		t.Fatal("expected db error on UpdateAssets failure")
	}
	if len(store.deletedKeys) != 3 {
		t.Fatalf("expected orphan cleanup DeleteObject after DB failure, dels=%v", store.deletedKeys)
	}
	repo.updateErr = nil

	// UploadAsset returns error if PutObject fails.
	store.putErr = errors.New("r2 down")
	if _, err := svc.UploadAsset(context.Background(), "biz-1", "hero", []byte("hero-img-2")); err == nil {
		t.Fatal("expected error on PutObject failure")
	}
	store.putErr = nil

	// DeleteAsset without configured storage returns ErrStorageUnavailable.
	svcNoStorage := appbusiness.NewProfileService(repo, nil)
	if _, err := svcNoStorage.DeleteAsset(context.Background(), "biz-1", "logo"); !errors.Is(err, appbusiness.ErrStorageUnavailable) {
		t.Fatalf("expected ErrStorageUnavailable on DeleteAsset, got %v", err)
	}
}

type fakeMapsResolver struct {
	out appbusiness.ResolvedMapsLocation
	err error
}

func (f *fakeMapsResolver) Resolve(_ context.Context, _ vo.ResolvableMapsURL) (appbusiness.ResolvedMapsLocation, error) {
	if f.err != nil {
		return appbusiness.ResolvedMapsLocation{}, f.err
	}
	return f.out, nil
}

func TestProfileService_ResolveMapsURL(t *testing.T) {
	t.Parallel()

	biz, _ := domainbusiness.New("biz-1", "Café Kupo", "MXN", "America/Merida", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	repo := &fakeBizRepo{items: map[string]*domainbusiness.Business{"biz-1": biz}}
	svc := appbusiness.NewProfileService(repo, nil)

	// Invalid URL rejected before resolver check.
	if _, err := svc.ResolveMapsURL(context.Background(), "https://evil.example/maps"); !errors.Is(err, vo.ErrInvalidMapsURL) {
		t.Fatalf("expected ErrInvalidMapsURL, got %v", err)
	}

	// Missing resolver -> ErrMapsResolverUnavailable.
	if _, err := svc.ResolveMapsURL(context.Background(), "https://maps.app.goo.gl/abc"); !errors.Is(err, appbusiness.ErrMapsResolverUnavailable) {
		t.Fatalf("expected ErrMapsResolverUnavailable, got %v", err)
	}

	coords, _ := vo.NewCoordinates(20.96737, -89.592586)
	canon, _ := vo.NewMapsURL("https://maps.app.goo.gl/abc")
	svc.SetMapsURLResolver(&fakeMapsResolver{
		out: appbusiness.ResolvedMapsLocation{
			Coordinates:      coords,
			MapsURL:          canon,
			SuggestedAddress: "Café Kupo Centro",
		},
	})

	res, err := svc.ResolveMapsURL(context.Background(), "https://maps.app.goo.gl/abc")
	if err != nil {
		t.Fatalf("ResolveMapsURL err: %v", err)
	}
	if res.Coordinates.Latitude != 20.96737 || res.MapsURL != canon || res.SuggestedAddress != "Café Kupo Centro" {
		t.Fatalf("unexpected resolved location: %+v", res)
	}

	// Propagates ErrMapsURLUnresolvable and ErrMapsResolverUpstream.
	svc.SetMapsURLResolver(&fakeMapsResolver{err: appbusiness.ErrMapsURLUnresolvable})
	if _, err := svc.ResolveMapsURL(context.Background(), "https://www.google.com/maps"); !errors.Is(err, appbusiness.ErrMapsURLUnresolvable) {
		t.Fatalf("expected ErrMapsURLUnresolvable, got %v", err)
	}
}
