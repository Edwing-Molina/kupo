// Package business implementa los casos de uso de consulta y actualización del perfil,
// ubicación y activos visuales de marca (logo/hero) del negocio (RF14, RF20).
package business

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	domainbusiness "cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

const immutableAssetCacheControl = "public, max-age=31536000, immutable"

var (
	// ErrStorageUnavailable indica que el Object Storage S3/R2 no está configurado.
	ErrStorageUnavailable = errors.New("object storage is not configured")
	// ErrInvalidImage indica formato no permitido (solo PNG/JPEG) o archivo corrupto.
	ErrInvalidImage = errors.New("invalid image format; only JPEG and PNG are supported")
	// ErrImageTooLarge indica que el archivo supera el límite máximo permitido (2 MiB).
	ErrImageTooLarge = errors.New("image file exceeds maximum allowed size of 2 MiB")
	// ErrImageDimensionsExceeded indica dimensiones superiores al límite anti-decompression bomb (4096x4096 / 16MP).
	ErrImageDimensionsExceeded = errors.New("image dimensions exceed maximum allowed limits")
	// ErrMapsURLUnresolvable indica que un enlace válido de Google Maps no contiene coordenadas extraíbles.
	ErrMapsURLUnresolvable = errors.New("could not extract coordinates from google maps url")
	// ErrMapsResolverUnavailable indica que el servicio de resolución de enlaces de Google Maps no está habilitado.
	ErrMapsResolverUnavailable = errors.New("google maps url resolver is not configured")
	// ErrMapsResolverUpstream indica un fallo de red o timeout al consultar redirecciones de Google Maps.
	ErrMapsResolverUpstream = errors.New("failed to reach google maps while resolving url")
)

// ResolvedMapsLocation representa el resultado validado de resolver un enlace de Google Maps (RF23).
type ResolvedMapsLocation struct {
	Coordinates      vo.Coordinates
	MapsURL          vo.MapsURL
	SuggestedAddress string
}

// MapsURLResolver extrae coordenadas y URL canónica desde enlaces oficiales de Google Maps (puerto en consumidor).
type MapsURLResolver interface {
	Resolve(ctx context.Context, raw vo.ResolvableMapsURL) (ResolvedMapsLocation, error)
}

// ProcessedImage encapsula la imagen optimizada lista para subir al Object Storage.
type ProcessedImage struct {
	Data        []byte
	ContentType string
	Extension   string // "jpg" o "png"
}

// Repository consulta y persiste el perfil extendido y activos visuales del negocio.
type Repository interface {
	GetByID(ctx context.Context, businessID string) (*domainbusiness.Business, error)
	UpdateProfile(ctx context.Context, b *domainbusiness.Business) error
	UpdateAssets(ctx context.Context, b *domainbusiness.Business) error
}

// AssetStorage gestiona carga y eliminación de objetos inmutables en S3/Cloudflare R2 (puerto en consumidor).
type AssetStorage interface {
	PutObject(ctx context.Context, key, contentType, cacheControl string, data []byte) (publicURL string, err error)
	DeleteObject(ctx context.Context, key string) error
}

// ImageProcessor valida, redimensiona, elimina EXIF y recomprime imágenes de marca en memoria.
type ImageProcessor interface {
	Process(ctx context.Context, kind domainbusiness.AssetKind, raw []byte, bgHex string) (ProcessedImage, error)
}

// WalletNotifier notifica cambios de perfil/marca del negocio a pases Wallet activos sin acoplar paquetes.
type WalletNotifier interface {
	NotifyBusinessPassesChanged(businessID string, updateClassOnly bool)
}

// ProfileService orquesta la consulta y actualización de ubicación, marca e imágenes del negocio (RF14, RF20, RF23).
type ProfileService struct {
	repo         Repository
	notifier     WalletNotifier
	storage      AssetStorage
	processor    ImageProcessor
	mapsResolver MapsURLResolver
	logger       *slog.Logger
}

// NewProfileService construye el servicio de perfil de negocio.
func NewProfileService(repo Repository, notifier WalletNotifier) *ProfileService {
	return &ProfileService{
		repo:     repo,
		notifier: notifier,
	}
}

// SetAssetDependencies inyecta opcionalmente storage S3/R2, procesador de imágenes y logger (degradación limpia).
func (s *ProfileService) SetAssetDependencies(storage AssetStorage, processor ImageProcessor, logger *slog.Logger) {
	s.storage = storage
	s.processor = processor
	s.logger = logger
}

// SetMapsURLResolver inyecta opcionalmente el adaptador anti-SSRF para resolver enlaces de Google Maps (RF23).
func (s *ProfileService) SetMapsURLResolver(resolver MapsURLResolver) {
	s.mapsResolver = resolver
}

// StorageEnabled indica si la subida de imágenes S3/R2 está habilitada en este entorno.
func (s *ProfileService) StorageEnabled() bool {
	return s.storage != nil && s.processor != nil
}

// UpdateProfileInput agrupa los campos configurables del perfil del negocio (RF14/RF23).
type UpdateProfileInput struct {
	BusinessID   string
	Latitude     *float64
	Longitude    *float64
	Address      string
	RelevantText string
	MapsURL      string
	BrandColor   string
}

// GetProfile devuelve el negocio con su ubicación, color de marca y URLs de imágenes actuales.
func (s *ProfileService) GetProfile(ctx context.Context, businessID string) (*domainbusiness.Business, error) {
	b, err := s.repo.GetByID(ctx, businessID)
	if err != nil {
		return nil, err
	}
	if b.BrandColor == "" {
		b.BrandColor = vo.DefaultBrandColor()
	}
	return b, nil
}

// UpdateProfile valida ubicación/color, actualiza el negocio y dispara sincronización silenciosa de Wallet.
func (s *ProfileService) UpdateProfile(ctx context.Context, in UpdateProfileInput) (*domainbusiness.Business, error) {
	loc, err := domainbusiness.NewLocationWithMapsURL(in.Latitude, in.Longitude, in.Address, in.RelevantText, in.MapsURL)
	if err != nil {
		return nil, err
	}
	color, err := vo.NewBrandColor(in.BrandColor)
	if err != nil {
		return nil, err
	}

	b, err := s.repo.GetByID(ctx, in.BusinessID)
	if err != nil {
		return nil, err
	}

	var oldAddr, oldEffectiveMapsURL string
	if b.Location != nil {
		oldAddr = b.Location.Address
		oldEffectiveMapsURL = b.Location.EffectiveMapsURL()
	}
	var newAddr, newEffectiveMapsURL string
	if loc != nil {
		newAddr = loc.Address
		newEffectiveMapsURL = loc.EffectiveMapsURL()
	}

	b.UpdateProfile(loc, color)

	if err := s.repo.UpdateProfile(ctx, b); err != nil {
		return nil, fmt.Errorf("update business profile: %w", err)
	}

	if s.notifier != nil {
		// Si cambió dirección o EffectiveMapsURL (campos en LoyaltyObject), sincroniza objetos silenciosamente (ADR 0011 B4).
		objectFieldsChanged := oldAddr != newAddr || oldEffectiveMapsURL != newEffectiveMapsURL
		s.notifier.NotifyBusinessPassesChanged(b.ID, !objectFieldsChanged)
	}
	return b, nil
}

// ResolveMapsURL valida y extrae coordenadas WGS 84 y enlace canónico desde una URL de Google Maps (RF23).
func (s *ProfileService) ResolveMapsURL(ctx context.Context, rawURL string) (ResolvedMapsLocation, error) {
	resolvable, err := vo.NewResolvableMapsURL(rawURL)
	if err != nil {
		return ResolvedMapsLocation{}, err
	}
	if s.mapsResolver == nil {
		return ResolvedMapsLocation{}, ErrMapsResolverUnavailable
	}
	resolved, err := s.mapsResolver.Resolve(ctx, resolvable)
	if err != nil {
		return ResolvedMapsLocation{}, err
	}
	if _, err := vo.NewCoordinates(resolved.Coordinates.Latitude, resolved.Coordinates.Longitude); err != nil {
		return ResolvedMapsLocation{}, ErrMapsURLUnresolvable
	}
	if resolved.MapsURL != "" {
		if _, err := vo.NewMapsURL(resolved.MapsURL.String()); err != nil {
			return ResolvedMapsLocation{}, err
		}
	}
	return resolved, nil
}

// UploadAsset valida, optimiza y sube logo o hero en S3/R2 con clave inmutable SHA-256 y limpieza segura (RF20).
func (s *ProfileService) UploadAsset(ctx context.Context, businessID, rawKind string, rawBytes []byte) (*domainbusiness.Business, error) {
	if !s.StorageEnabled() {
		return nil, ErrStorageUnavailable
	}
	kind, err := domainbusiness.ParseAssetKind(rawKind)
	if err != nil {
		return nil, err
	}
	if len(rawBytes) == 0 {
		return nil, ErrInvalidImage
	}

	b, err := s.repo.GetByID(ctx, businessID)
	if err != nil {
		return nil, err
	}
	bgHex := b.BrandColor.String()
	oldKey := b.AssetObjectKey(kind)

	processed, err := s.processor.Process(ctx, kind, rawBytes, bgHex)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(processed.Data)
	hashPrefix := hex.EncodeToString(sum[:])[:12]
	tenantPrefix := fmt.Sprintf("businesses/%s/", b.ID)
	newKey := fmt.Sprintf("%s%s-%s.%s", tenantPrefix, string(kind), hashPrefix, processed.Extension)

	// Deduplicación: si la clave exacta ya es la activa, evitar re-escribir o borrar el objeto actual.
	if newKey == oldKey {
		return b, nil
	}

	publicURL, err := s.storage.PutObject(ctx, newKey, processed.ContentType, immutableAssetCacheControl, processed.Data)
	if err != nil {
		return nil, fmt.Errorf("upload business asset: %w", err)
	}

	b.SetAsset(kind, publicURL, newKey)
	if err := s.repo.UpdateAssets(ctx, b); err != nil {
		// Limpieza best-effort del nuevo objeto para evitar huérfanos en S3/R2 si PostgreSQL falla.
		if delErr := s.storage.DeleteObject(ctx, newKey); delErr != nil && s.logger != nil {
			s.logger.Warn("failed to clean up orphan business asset after db error", "business_id", b.ID, "kind", kind, "err", delErr)
		}
		return nil, fmt.Errorf("persist business asset: %w", err)
	}

	// Borrado best-effort del objeto anterior solo tras confirmar PostgreSQL y validando prefijo multi-tenant.
	if oldKey != "" && oldKey != newKey && strings.HasPrefix(oldKey, tenantPrefix) {
		if delErr := s.storage.DeleteObject(ctx, oldKey); delErr != nil && s.logger != nil {
			s.logger.Warn("failed to delete previous business asset", "business_id", b.ID, "kind", kind, "err", delErr)
		}
	}

	if s.notifier != nil {
		s.notifier.NotifyBusinessPassesChanged(b.ID, true)
	}
	return b, nil
}

// DeleteAsset limpia el logo o hero del negocio en BD, borra best-effort en S3/R2 y sincroniza Wallet (RF20).
func (s *ProfileService) DeleteAsset(ctx context.Context, businessID, rawKind string) (*domainbusiness.Business, error) {
	if !s.StorageEnabled() {
		return nil, ErrStorageUnavailable
	}
	kind, err := domainbusiness.ParseAssetKind(rawKind)
	if err != nil {
		return nil, err
	}

	b, err := s.repo.GetByID(ctx, businessID)
	if err != nil {
		return nil, err
	}
	oldKey := b.AssetObjectKey(kind)
	if oldKey == "" {
		return b, nil
	}

	b.ClearAsset(kind)
	if err := s.repo.UpdateAssets(ctx, b); err != nil {
		return nil, fmt.Errorf("clear business asset: %w", err)
	}

	tenantPrefix := fmt.Sprintf("businesses/%s/", b.ID)
	if s.storage != nil && strings.HasPrefix(oldKey, tenantPrefix) {
		if delErr := s.storage.DeleteObject(ctx, oldKey); delErr != nil && s.logger != nil {
			s.logger.Warn("failed to delete business asset from storage", "business_id", b.ID, "kind", kind, "err", delErr)
		}
	}

	if s.notifier != nil {
		s.notifier.NotifyBusinessPassesChanged(b.ID, true)
	}
	return b, nil
}
