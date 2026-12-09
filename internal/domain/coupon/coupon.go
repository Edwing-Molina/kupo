// Package coupon modela cupones inmutables, cálculo de descuentos en enteros y redenciones.
package coupon

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"cupones-app/internal/domain/vo"
)

var (
	// ErrCouponNotFound indica que el cupón no existe en el negocio.
	ErrCouponNotFound = errors.New("coupon not found")
	// ErrCouponCodeAlreadyExists indica que el código ya existe en el negocio.
	ErrCouponCodeAlreadyExists = errors.New("coupon code already exists")
	// ErrInvalidCouponCode indica un código fuera del patrón [A-Z0-9_-]{3,32}.
	ErrInvalidCouponCode = errors.New("invalid coupon code")
	// ErrInvalidDiscount indica una configuración de descuento inválida.
	ErrInvalidDiscount = errors.New("invalid discount configuration")
	// ErrInvalidDateRange indica que expires_at no es posterior a starts_at.
	ErrInvalidDateRange = errors.New("expires_at must be after starts_at")
	// ErrInvalidMaxUses indica que max_uses <= 0.
	ErrInvalidMaxUses = errors.New("max_uses must be greater than zero")
	// ErrCouponExpired indica que el cupón ya venció.
	ErrCouponExpired = errors.New("coupon expired")
	// ErrCouponNotStarted indica que el cupón aún no inicia su vigencia.
	ErrCouponNotStarted = errors.New("coupon not started yet")
	// ErrCouponRevoked indica que el cupón fue revocado por un administrador.
	ErrCouponRevoked = errors.New("coupon revoked")
	// ErrCouponExhausted indica que el cupón alcanzó su límite máximo de usos.
	ErrCouponExhausted = errors.New("coupon exhausted")
	// ErrCouponAlreadyRedeemedByUser indica que el cliente ya usó este cupón.
	ErrCouponAlreadyRedeemedByUser = errors.New("coupon already redeemed by customer")
	// ErrCouponNotOwnedByCustomer indica que un cupón personal pertenece a otro cliente.
	ErrCouponNotOwnedByCustomer = errors.New("coupon does not belong to customer")
	// ErrCurrencyMismatch indica que la moneda de la orden no coincide con la del cupón.
	ErrCurrencyMismatch = errors.New("currency mismatch")
	// ErrMinOrderNotMet indica que el monto de compra no alcanza el mínimo requerido.
	ErrMinOrderNotMet = errors.New("minimum order amount not met")
	// ErrInvalidOrderAmount indica que el monto de compra debe ser > 0 para descuentos monetarios.
	ErrInvalidOrderAmount = errors.New("order amount must be greater than zero")
)

var codePattern = regexp.MustCompile(`^[A-Z0-9_-]{3,32}$`)

// Code es el Value Object normalizado del código de cupón.
type Code string

// NewCode normaliza (trim + uppercase) y valida el código de cupón.
func NewCode(raw string) (Code, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if !codePattern.MatchString(normalized) {
		return "", ErrInvalidCouponCode
	}
	return Code(normalized), nil
}

// DiscountType define las modalidades de beneficio soportadas en Kupo.
type DiscountType string

// Tipos de beneficio soportados en cupones.
const (
	DiscountPercentage  DiscountType = "PERCENTAGE"
	DiscountFixedAmount DiscountType = "FIXED_AMOUNT"
	DiscountFreeReward  DiscountType = "FREE_REWARD"
)

// Status define el ciclo de vida del cupón (inmutable salvo ACTIVE -> REVOKED).
type Status string

// Estados posibles de un cupón.
const (
	StatusActive  Status = "ACTIVE"
	StatusRevoked Status = "REVOKED"
)

// CreateParams encapsula los datos de creación de un cupón.
type CreateParams struct {
	ID                string
	BusinessID        string
	CustomerID        string // opcional; si no está vacío, es cupón personal de lealtad
	Code              string
	IsPublic          bool
	DiscountType      DiscountType
	DiscountValue     int64
	Currency          vo.Currency
	RewardTitle       string
	MinOrderAmount    int64
	MaxDiscountAmount *int64
	MaxUses           int
	StartsAt          time.Time
	ExpiresAt         time.Time
}

// Coupon representa un cupón de campaña o personal de lealtad perteneciente a un negocio.
type Coupon struct {
	ID                string
	BusinessID        string
	CustomerID        string
	Code              Code
	IsPublic          bool
	DiscountType      DiscountType
	DiscountValue     int64
	Currency          vo.Currency
	RewardTitle       string
	MinOrderAmount    int64
	MaxDiscountAmount *int64
	MaxUses           int
	UsedCount         int
	StartsAt          time.Time
	ExpiresAt         time.Time
	Status            Status
	CreatedAt         time.Time
}

// New construye un cupón validando todas sus invariantes de dominio.
func New(p CreateParams, now time.Time) (*Coupon, error) {
	p.ID = strings.TrimSpace(p.ID)
	p.BusinessID = strings.TrimSpace(p.BusinessID)
	p.CustomerID = strings.TrimSpace(p.CustomerID)

	code, err := NewCode(p.Code)
	if err != nil {
		return nil, err
	}
	if p.MaxUses <= 0 {
		return nil, ErrInvalidMaxUses
	}
	startsUTC := p.StartsAt.UTC()
	expiresUTC := p.ExpiresAt.UTC()
	if !expiresUTC.After(startsUTC) {
		return nil, ErrInvalidDateRange
	}
	if p.MinOrderAmount < 0 {
		return nil, ErrInvalidDiscount
	}

	var maxCapCopy *int64
	if p.MaxDiscountAmount != nil {
		if *p.MaxDiscountAmount <= 0 {
			return nil, ErrInvalidDiscount
		}
		v := *p.MaxDiscountAmount
		maxCapCopy = &v
	}

	switch p.DiscountType {
	case DiscountPercentage:
		if p.DiscountValue < 1 || p.DiscountValue > 100 {
			return nil, ErrInvalidDiscount
		}
		if p.Currency != "" {
			c, err := vo.NewCurrency(string(p.Currency))
			if err != nil {
				return nil, ErrInvalidDiscount
			}
			p.Currency = c
		}
	case DiscountFixedAmount:
		if p.DiscountValue <= 0 {
			return nil, ErrInvalidDiscount
		}
		c, err := vo.NewCurrency(string(p.Currency))
		if err != nil {
			return nil, ErrInvalidDiscount
		}
		p.Currency = c
	case DiscountFreeReward:
		p.RewardTitle = strings.TrimSpace(p.RewardTitle)
		if p.RewardTitle == "" {
			return nil, ErrInvalidDiscount
		}
	default:
		return nil, ErrInvalidDiscount
	}

	// Un cupón personal de lealtad nunca puede ser público.
	isPublic := p.IsPublic
	if p.CustomerID != "" {
		isPublic = false
	}

	return &Coupon{
		ID:                p.ID,
		BusinessID:        p.BusinessID,
		CustomerID:        p.CustomerID,
		Code:              code,
		IsPublic:          isPublic,
		DiscountType:      p.DiscountType,
		DiscountValue:     p.DiscountValue,
		Currency:          p.Currency,
		RewardTitle:       p.RewardTitle,
		MinOrderAmount:    p.MinOrderAmount,
		MaxDiscountAmount: maxCapCopy,
		MaxUses:           p.MaxUses,
		UsedCount:         0,
		StartsAt:          startsUTC,
		ExpiresAt:         expiresUTC,
		Status:            StatusActive,
		CreatedAt:         now.UTC(),
	}, nil
}

// EvaluationResult contiene el cálculo puro de aplicar un cupón a una orden.
type EvaluationResult struct {
	OrderAmount    int64
	DiscountAmount int64
	FinalAmount    int64
	Currency       vo.Currency
	RewardTitle    string
}

// Evaluate valida elegibilidad y calcula el descuento sin mutar el estado del cupón.
func (c *Coupon) Evaluate(customerID string, orderAmount int64, currency vo.Currency, now time.Time) (EvaluationResult, error) {
	if c.Status == StatusRevoked {
		return EvaluationResult{}, ErrCouponRevoked
	}
	if c.CustomerID != "" && c.CustomerID != strings.TrimSpace(customerID) {
		return EvaluationResult{}, ErrCouponNotOwnedByCustomer
	}

	nowUTC := now.UTC()
	if nowUTC.Before(c.StartsAt) {
		return EvaluationResult{}, ErrCouponNotStarted
	}
	if !nowUTC.Before(c.ExpiresAt) {
		return EvaluationResult{}, ErrCouponExpired
	}
	if c.UsedCount >= c.MaxUses {
		return EvaluationResult{}, ErrCouponExhausted
	}

	if c.DiscountType == DiscountFreeReward {
		if orderAmount < 0 {
			return EvaluationResult{}, ErrInvalidOrderAmount
		}
		return EvaluationResult{
			OrderAmount:    orderAmount,
			DiscountAmount: 0,
			FinalAmount:    orderAmount,
			Currency:       currency,
			RewardTitle:    c.RewardTitle,
		}, nil
	}

	if orderAmount <= 0 {
		return EvaluationResult{}, ErrInvalidOrderAmount
	}
	if c.Currency != "" && currency != c.Currency {
		return EvaluationResult{}, ErrCurrencyMismatch
	}
	if orderAmount < c.MinOrderAmount {
		return EvaluationResult{}, ErrMinOrderNotMet
	}

	var discount int64
	switch c.DiscountType {
	case DiscountPercentage:
		// Aritmética libre de integer overflow para todo orderAmount > 0 y DiscountValue en [1, 100].
		discount = (orderAmount/100)*c.DiscountValue + ((orderAmount%100)*c.DiscountValue)/100
		if c.MaxDiscountAmount != nil && discount > *c.MaxDiscountAmount {
			discount = *c.MaxDiscountAmount
		}
	case DiscountFixedAmount:
		discount = c.DiscountValue
	}

	if discount < 0 {
		discount = 0
	}
	if discount > orderAmount {
		discount = orderAmount
	}

	return EvaluationResult{
		OrderAmount:    orderAmount,
		DiscountAmount: discount,
		FinalAmount:    orderAmount - discount,
		Currency:       currency,
	}, nil
}

// Revoke desactiva el cupón de forma idempotente.
func (c *Coupon) Revoke() {
	c.Status = StatusRevoked
}

// Redemption representa el registro inmutable de una redención confirmada por Recepción.
type Redemption struct {
	ID                string
	BusinessID        string
	CouponID          string
	CustomerID        string
	RedeemedByStaffID string
	IdempotencyKey    string
	OrderAmount       int64
	DiscountAmount    int64
	FinalAmount       int64
	Currency          vo.Currency
	RedeemedAt        time.Time
}
