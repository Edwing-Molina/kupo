// Package loyalty modela el programa de sellos por negocio, su vigencia y el consumo FEFO/FIFO.
package loyalty

import (
	"errors"
	"sort"
	"strings"
	"time"

	"cupones-app/internal/domain/vo"
)

var (
	// ErrLoyaltyProgramNotConfigured indica que el negocio no tiene programa de sellos activo.
	ErrLoyaltyProgramNotConfigured = errors.New("loyalty program not configured")
	// ErrInvalidStampsGoal indica una meta de sellos <= 0.
	ErrInvalidStampsGoal = errors.New("stamps goal must be greater than zero")
	// ErrInvalidRewardConfig indica una configuración inválida de recompensa.
	ErrInvalidRewardConfig = errors.New("invalid reward configuration")
	// ErrInvalidStampExpiration indica valor o unidad de expiración inválidos.
	ErrInvalidStampExpiration = errors.New("invalid stamp expiration")
	// ErrInvalidDailyLimit indica un límite diario de sellos <= 0.
	ErrInvalidDailyLimit = errors.New("max stamps per day must be at least 1")
	// ErrStampDailyLimitReached indica que el cliente alcanzó el máximo diario de sellos.
	ErrStampDailyLimitReached = errors.New("daily stamp limit reached")
)

// ExpirationUnit define las unidades soportadas para la vigencia de sellos.
type ExpirationUnit string

// Unidades válidas de expiración de sellos.
const (
	UnitDays   ExpirationUnit = "DAYS"
	UnitWeeks  ExpirationUnit = "WEEKS"
	UnitMonths ExpirationUnit = "MONTHS"
	UnitYears  ExpirationUnit = "YEARS"
)

// StampExpiration define el tiempo de vigencia configurable para cada sello.
type StampExpiration struct {
	Value int
	Unit  ExpirationUnit
}

// NewStampExpiration valida valor (> 0) y unidad permitida.
func NewStampExpiration(value int, unit ExpirationUnit) (StampExpiration, error) {
	if value <= 0 {
		return StampExpiration{}, ErrInvalidStampExpiration
	}
	switch unit {
	case UnitDays, UnitWeeks, UnitMonths, UnitYears:
		return StampExpiration{Value: value, Unit: unit}, nil
	default:
		return StampExpiration{}, ErrInvalidStampExpiration
	}
}

// CalculateExpiresAt calcula la fecha de expiración en UTC a partir de un instante dado.
func (e StampExpiration) CalculateExpiresAt(from time.Time) time.Time {
	base := from.UTC()
	switch e.Unit {
	case UnitDays:
		return base.AddDate(0, 0, e.Value)
	case UnitWeeks:
		return base.AddDate(0, 0, e.Value*7)
	case UnitMonths:
		return base.AddDate(0, e.Value, 0)
	case UnitYears:
		return base.AddDate(e.Value, 0, 0)
	default:
		return base
	}
}

// RewardType define el tipo de beneficio del cupón emitido al completar la tarjeta.
type RewardType string

// Tipos de recompensa otorgados al completar una tarjeta de sellos.
const (
	RewardPercentage  RewardType = "PERCENTAGE"
	RewardFixedAmount RewardType = "FIXED_AMOUNT"
	RewardFree        RewardType = "FREE_REWARD"
)

// ProgramParams encapsula los parámetros de creación/actualización del programa de sellos.
type ProgramParams struct {
	BusinessID      string
	StampsGoal      int
	RewardType      RewardType
	RewardValue     int64
	RewardCurrency  vo.Currency
	RewardTitle     string
	RewardValidDays int
	StampExpiration *StampExpiration
	MaxStampsPerDay *int
}

// Program representa la configuración de lealtad por sellos de un negocio.
type Program struct {
	BusinessID      string
	StampsGoal      int
	RewardType      RewardType
	RewardValue     int64
	RewardCurrency  vo.Currency
	RewardTitle     string
	RewardValidDays int
	StampExpiration *StampExpiration
	MaxStampsPerDay *int
	UpdatedAt       time.Time
}

// NewProgram valida invariantes y construye un programa de lealtad por sellos.
func NewProgram(p ProgramParams, now time.Time) (*Program, error) {
	p.BusinessID = strings.TrimSpace(p.BusinessID)
	if p.BusinessID == "" || p.StampsGoal <= 0 {
		return nil, ErrInvalidStampsGoal
	}
	if p.RewardValidDays <= 0 {
		return nil, ErrInvalidRewardConfig
	}
	if p.MaxStampsPerDay != nil && *p.MaxStampsPerDay < 1 {
		return nil, ErrInvalidDailyLimit
	}

	var expCopy *StampExpiration
	if p.StampExpiration != nil {
		validated, err := NewStampExpiration(p.StampExpiration.Value, p.StampExpiration.Unit)
		if err != nil {
			return nil, err
		}
		expCopy = &validated
	}

	switch p.RewardType {
	case RewardPercentage:
		if p.RewardValue < 1 || p.RewardValue > 100 {
			return nil, ErrInvalidRewardConfig
		}
	case RewardFixedAmount:
		if p.RewardValue <= 0 {
			return nil, ErrInvalidRewardConfig
		}
		c, err := vo.NewCurrency(string(p.RewardCurrency))
		if err != nil {
			return nil, ErrInvalidRewardConfig
		}
		p.RewardCurrency = c
	case RewardFree:
		p.RewardTitle = strings.TrimSpace(p.RewardTitle)
		if p.RewardTitle == "" {
			return nil, ErrInvalidRewardConfig
		}
	default:
		return nil, ErrInvalidRewardConfig
	}

	var maxDayCopy *int
	if p.MaxStampsPerDay != nil {
		v := *p.MaxStampsPerDay
		maxDayCopy = &v
	}

	return &Program{
		BusinessID:      p.BusinessID,
		StampsGoal:      p.StampsGoal,
		RewardType:      p.RewardType,
		RewardValue:     p.RewardValue,
		RewardCurrency:  p.RewardCurrency,
		RewardTitle:     p.RewardTitle,
		RewardValidDays: p.RewardValidDays,
		StampExpiration: expCopy,
		MaxStampsPerDay: maxDayCopy,
		UpdatedAt:       now.UTC(),
	}, nil
}

// Stamp representa un sello individual otorgado a un cliente en un negocio.
type Stamp struct {
	ID                      string
	BusinessID              string
	CustomerID              string
	GrantedByStaffID        string
	IdempotencyKey          string
	ExpiresAt               *time.Time
	ConsumedAt              *time.Time
	RewardCouponID          *string
	TriggeredRewardCouponID *string
	CreatedAt               time.Time
}

// IsActive indica si el sello no ha sido consumido y sigue vigente en el instante now (UTC).
func (s Stamp) IsActive(now time.Time) bool {
	if s.ConsumedAt != nil {
		return false
	}
	if s.ExpiresAt != nil && !s.ExpiresAt.After(now.UTC()) {
		return false
	}
	return true
}

// SelectStampsForReward filtra sellos vigentes, los ordena FEFO/FIFO (próximos a vencer primero,
// luego los sin expiración por orden de creación) y selecciona los primeros `goal` sellos si se alcanza la meta,
// conservando los sellos excedentes en `remaining`.
func SelectStampsForReward(stamps []Stamp, goal int, now time.Time) (consumed []Stamp, remaining []Stamp, reached bool) {
	if goal <= 0 {
		return nil, nil, false
	}

	active := make([]Stamp, 0, len(stamps))
	for _, s := range stamps {
		if s.IsActive(now) {
			active = append(active, s)
		}
	}

	sort.SliceStable(active, func(i, j int) bool {
		a, b := active[i], active[j]
		switch {
		case a.ExpiresAt != nil && b.ExpiresAt == nil:
			return true
		case a.ExpiresAt == nil && b.ExpiresAt != nil:
			return false
		case a.ExpiresAt != nil && b.ExpiresAt != nil && !a.ExpiresAt.Equal(*b.ExpiresAt):
			return a.ExpiresAt.Before(*b.ExpiresAt)
		default:
			return a.CreatedAt.Before(b.CreatedAt)
		}
	})

	if len(active) < goal {
		return nil, active, false
	}
	return active[:goal], active[goal:], true
}
