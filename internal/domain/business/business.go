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
	ID         string
	Name       string
	Currency   vo.Currency
	Timezone   string
	Location   *Location
	BrandColor vo.BrandColor
	CreatedAt  time.Time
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
