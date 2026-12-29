// Package business implementa los casos de uso de consulta y actualización del perfil y ubicación del negocio (RF14).
package business

import (
	"context"
	"fmt"

	domainbusiness "cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

// Repository consulta y persiste el perfil extendido (ubicación y marca) del negocio.
type Repository interface {
	GetByID(ctx context.Context, businessID string) (*domainbusiness.Business, error)
	UpdateProfile(ctx context.Context, b *domainbusiness.Business) error
}

// WalletNotifier notifica cambios de perfil del negocio a pases Wallet activos sin acoplar paquetes.
type WalletNotifier interface {
	NotifyBusinessPassesChanged(businessID string, updateClassOnly bool)
}

// ProfileService orquesta la consulta y actualización de ubicación y color de marca (RF14).
type ProfileService struct {
	repo     Repository
	notifier WalletNotifier
}

// NewProfileService construye el servicio de perfil de negocio.
func NewProfileService(repo Repository, notifier WalletNotifier) *ProfileService {
	return &ProfileService{
		repo:     repo,
		notifier: notifier,
	}
}

// UpdateProfileInput agrupa los campos configurables del perfil del negocio (RF14).
type UpdateProfileInput struct {
	BusinessID   string
	Latitude     *float64
	Longitude    *float64
	Address      string
	RelevantText string
	BrandColor   string
}

// GetProfile devuelve el negocio con su ubicación y color de marca actual.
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
	loc, err := domainbusiness.NewLocation(in.Latitude, in.Longitude, in.Address, in.RelevantText)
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
	b.UpdateProfile(loc, color)

	if err := s.repo.UpdateProfile(ctx, b); err != nil {
		return nil, fmt.Errorf("update business profile: %w", err)
	}

	if s.notifier != nil {
		s.notifier.NotifyBusinessPassesChanged(b.ID, true)
	}
	return b, nil
}
