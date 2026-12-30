// Package business modela la entidad de negocio físico (tenant) y su zona horaria IANA.
package business

import (
	"errors"
	"strings"
	"time"

	"cupones-app/internal/domain/vo"
)

var (
	// ErrInvalidBusinessID indica un identificador de negocio vacío.
	ErrInvalidBusinessID = errors.New("invalid business id")
	// ErrInvalidBusinessName indica un nombre de negocio vacío o demasiado largo.
	ErrInvalidBusinessName = errors.New("invalid business name")
	// ErrInvalidTimezone indica una zona horaria IANA inválida.
	ErrInvalidTimezone = errors.New("invalid IANA timezone")
)

// Business representa un comercio físico registrado en Kupo (tenant).
type Business struct {
	ID            string
	Name          string
	Currency      vo.Currency
	Timezone      string
	Location      *Location
	BrandColor    vo.BrandColor
	LogoURL       string
	LogoObjectKey string
	HeroImageURL  string
	HeroObjectKey string
	CreatedAt     time.Time
}

// New construye un negocio validando nombre, moneda ISO 4217 y zona horaria IANA.
func New(id, name, currencyRaw, timezone string, now time.Time) (*Business, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrInvalidBusinessID
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, ErrInvalidBusinessName
	}
	currency, err := vo.NewCurrency(currencyRaw)
	if err != nil {
		return nil, err
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		return nil, ErrInvalidTimezone
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, ErrInvalidTimezone
	}

	return &Business{
		ID:         id,
		Name:       name,
		Currency:   currency,
		Timezone:   tz,
		BrandColor: vo.DefaultBrandColor(),
		CreatedAt:  now.UTC(),
	}, nil
}

// UpdateProfile actualiza la ubicación principal y el color de marca del negocio.
func (b *Business) UpdateProfile(loc *Location, color vo.BrandColor) {
	b.Location = loc
	if color == "" {
		b.BrandColor = vo.DefaultBrandColor()
		return
	}
	b.BrandColor = color
}

// AssetObjectKey devuelve la clave actual del objeto en Object Storage para el tipo indicado.
func (b *Business) AssetObjectKey(kind AssetKind) string {
	switch kind {
	case AssetLogo:
		return b.LogoObjectKey
	case AssetHero:
		return b.HeroObjectKey
	default:
		return ""
	}
}

// SetAsset asigna URL pública y clave inmutable del asset visual del negocio (RF20).
func (b *Business) SetAsset(kind AssetKind, publicURL, objectKey string) {
	switch kind {
	case AssetLogo:
		b.LogoURL = strings.TrimSpace(publicURL)
		b.LogoObjectKey = strings.TrimSpace(objectKey)
	case AssetHero:
		b.HeroImageURL = strings.TrimSpace(publicURL)
		b.HeroObjectKey = strings.TrimSpace(objectKey)
	}
}

// ClearAsset elimina las referencias del asset visual del negocio (RF20).
func (b *Business) ClearAsset(kind AssetKind) {
	b.SetAsset(kind, "", "")
}

// LocalDayRangeUTC calcula el rango [inicio, fin) en UTC correspondiente al día local del negocio para un instante dado.
func (b *Business) LocalDayRangeUTC(at time.Time) (time.Time, time.Time, error) {
	loc, err := time.LoadLocation(b.Timezone)
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidTimezone
	}
	local := at.In(loc)
	startLocal := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	endLocal := startLocal.AddDate(0, 0, 1)
	return startLocal.UTC(), endLocal.UTC(), nil
}
