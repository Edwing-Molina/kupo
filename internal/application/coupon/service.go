// Package coupon implementa los casos de uso de creación, validación, redención atómica/idempotente y revocación de cupones (RF07-RF10).
package coupon

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cupones-app/internal/application"
	"cupones-app/internal/domain/clock"
	domaincoupon "cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/vo"
)

// Repository persiste, bloquea y consulta cupones por negocio.
type Repository interface {
	Create(ctx context.Context, c *domaincoupon.Coupon) error
	ListByBusiness(ctx context.Context, businessID string) ([]*domaincoupon.Coupon, error)
	GetByCodeOrID(ctx context.Context, businessID, couponID, code string) (*domaincoupon.Coupon, error)
	GetForUpdate(ctx context.Context, businessID, couponID, code string) (*domaincoupon.Coupon, error)
	IncrementUsedCount(ctx context.Context, couponID string) error
	UpdateStatus(ctx context.Context, businessID, couponID string, status domaincoupon.Status) error
}

// RedemptionRepository gestiona persistencia e idempotencia de redenciones.
type RedemptionRepository interface {
	GetByIdempotencyKey(ctx context.Context, businessID, key string) (*domaincoupon.Redemption, error)
	HasCustomerRedeemed(ctx context.Context, couponID, customerID string) (bool, error)
	Create(ctx context.Context, r *domaincoupon.Redemption) error
}

// BusinessLinker vincula al cliente con el negocio en business_customers.
type BusinessLinker interface {
	LinkCustomer(ctx context.Context, businessID, customerID string) error
}

// WalletNotifier notifica cambios de cupones a pases Wallet sin acoplar paquetes de aplicación.
type WalletNotifier interface {
	NotifyCustomerPassChanged(businessID, customerID, message string, notifyPush bool)
	NotifyBusinessPassesChanged(businessID string, updateClassOnly bool)
}

// Service orquesta los casos de uso de cupones.
type Service struct {
	tx          application.TxManager
	coupons     Repository
	redemptions RedemptionRepository
	linker      BusinessLinker
	clk         clock.Clock
	ids         clock.IDGenerator
	wallet      WalletNotifier
}

// SetWalletNotifier inyecta opcionalmente el notificador de pases Wallet (RF18).
func (s *Service) SetWalletNotifier(w WalletNotifier) {
	s.wallet = w
}

// NewService construye el servicio de aplicación de cupones.
func NewService(
	tx application.TxManager,
	coupons Repository,
	redemptions RedemptionRepository,
	linker BusinessLinker,
	clk clock.Clock,
	ids clock.IDGenerator,
) *Service {
	return &Service{
		tx:          tx,
		coupons:     coupons,
		redemptions: redemptions,
		linker:      linker,
		clk:         clk,
		ids:         ids,
	}
}

// CreateInput define la creación de un cupón de campaña por el Administrador (RF07).
type CreateInput struct {
	BusinessID        string
	Code              string
	IsPublic          bool
	DiscountType      domaincoupon.DiscountType
	DiscountValue     int64
	Currency          vo.Currency
	RewardTitle       string
	MinOrderAmount    int64
	MaxDiscountAmount *int64
	MaxUses           int
	StartsAt          time.Time
	ExpiresAt         time.Time
}

// Create crea un cupón de campaña inmutable bajo el negocio del Administrador (RF07).
func (s *Service) Create(ctx context.Context, in CreateInput) (*domaincoupon.Coupon, error) {
	id, err := s.ids.NewID()
	if err != nil {
		return nil, fmt.Errorf("generate coupon id: %w", err)
	}

	now := s.clk.Now().UTC()
	c, err := domaincoupon.New(domaincoupon.CreateParams{
		ID:                id,
		BusinessID:        in.BusinessID,
		Code:              in.Code,
		IsPublic:          in.IsPublic,
		DiscountType:      in.DiscountType,
		DiscountValue:     in.DiscountValue,
		Currency:          in.Currency,
		RewardTitle:       in.RewardTitle,
		MinOrderAmount:    in.MinOrderAmount,
		MaxDiscountAmount: in.MaxDiscountAmount,
		MaxUses:           in.MaxUses,
		StartsAt:          in.StartsAt,
		ExpiresAt:         in.ExpiresAt,
	}, now)
	if err != nil {
		return nil, err
	}

	if err := s.coupons.Create(ctx, c); err != nil {
		return nil, fmt.Errorf("persist coupon: %w", err)
	}
	if s.wallet != nil && c.IsPublic && !c.StartsAt.After(now) {
		s.wallet.NotifyBusinessPassesChanged(c.BusinessID, false)
	}
	return c, nil
}

// List devuelve los cupones pertenecientes al negocio autenticado (RF07, RF10).
func (s *Service) List(ctx context.Context, businessID string) ([]*domaincoupon.Coupon, error) {
	return s.coupons.ListByBusiness(ctx, businessID)
}

// ValidateInput define una previsualización sin consumo (RF08).
type ValidateInput struct {
	BusinessID  string
	CouponID    string
	Code        string
	CustomerID  string
	OrderAmount int64
	Currency    vo.Currency
}

// Validate comprueba elegibilidad y calcula el descuento sin modificar el estado del cupón (RF08).
func (s *Service) Validate(ctx context.Context, in ValidateInput) (domaincoupon.EvaluationResult, error) {
	normalizedCode, err := normalizeLookupCode(in.CouponID, in.Code)
	if err != nil {
		return domaincoupon.EvaluationResult{}, err
	}

	c, err := s.coupons.GetByCodeOrID(ctx, in.BusinessID, strings.TrimSpace(in.CouponID), normalizedCode)
	if err != nil {
		return domaincoupon.EvaluationResult{}, err
	}

	used, err := s.redemptions.HasCustomerRedeemed(ctx, c.ID, in.CustomerID)
	if err != nil {
		return domaincoupon.EvaluationResult{}, fmt.Errorf("check prior customer redemption: %w", err)
	}
	if used {
		return domaincoupon.EvaluationResult{}, domaincoupon.ErrCouponAlreadyRedeemedByUser
	}

	return c.Evaluate(in.CustomerID, in.OrderAmount, in.Currency, s.clk.Now().UTC())
}

// RedeemInput define la redención física confirmada por Recepción (RF09).
type RedeemInput struct {
	BusinessID     string
	CouponID       string
	Code           string
	CustomerID     string
	StaffID        string
	IdempotencyKey string
	OrderAmount    int64
	Currency       vo.Currency
}

// Redeem ejecuta la redención de forma atómica e idempotente (bloqueo FOR UPDATE primero, luego chequeo idempotente).
func (s *Service) Redeem(ctx context.Context, in RedeemInput) (*domaincoupon.Redemption, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" {
		return nil, application.ErrMissingIdempotencyKey
	}

	normalizedCode, err := normalizeLookupCode(in.CouponID, in.Code)
	if err != nil {
		return nil, err
	}

	var (
		result   *domaincoupon.Redemption
		replayed bool
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		// 1. Bloquear primero la fila del cupón para serializar carreras y reintentos concurrentes.
		c, err := s.coupons.GetForUpdate(txCtx, in.BusinessID, strings.TrimSpace(in.CouponID), normalizedCode)
		if err != nil {
			return err
		}

		// 2. Comprobar idempotencia dentro del lock (nil, nil indica que no existe registro previo).
		existing, err := s.redemptions.GetByIdempotencyKey(txCtx, in.BusinessID, key)
		if err != nil {
			return fmt.Errorf("lookup redemption idempotency key: %w", err)
		}
		if existing != nil {
			if existing.CouponID != c.ID || existing.CustomerID != in.CustomerID ||
				existing.OrderAmount != in.OrderAmount || existing.Currency != in.Currency {
				return application.ErrIdempotencyConflict
			}
			result = existing
			replayed = true
			return nil
		}

		// 3. Verificar límite de 1 uso por cliente.
		alreadyUsed, err := s.redemptions.HasCustomerRedeemed(txCtx, c.ID, in.CustomerID)
		if err != nil {
			return fmt.Errorf("check customer redemption: %w", err)
		}
		if alreadyUsed {
			return domaincoupon.ErrCouponAlreadyRedeemedByUser
		}

		// 4. Evaluar reglas de dominio en UTC.
		now := s.clk.Now().UTC()
		eval, err := c.Evaluate(in.CustomerID, in.OrderAmount, in.Currency, now)
		if err != nil {
			return err
		}

		redemptionID, err := s.ids.NewID()
		if err != nil {
			return fmt.Errorf("generate redemption id: %w", err)
		}

		rec := &domaincoupon.Redemption{
			ID:                redemptionID,
			BusinessID:        in.BusinessID,
			CouponID:          c.ID,
			CustomerID:        in.CustomerID,
			RedeemedByStaffID: in.StaffID,
			IdempotencyKey:    key,
			OrderAmount:       eval.OrderAmount,
			DiscountAmount:    eval.DiscountAmount,
			FinalAmount:       eval.FinalAmount,
			Currency:          eval.Currency,
			RedeemedAt:        now,
		}

		if err := s.redemptions.Create(txCtx, rec); err != nil {
			return fmt.Errorf("persist redemption: %w", err)
		}
		if err := s.linker.LinkCustomer(txCtx, in.BusinessID, in.CustomerID); err != nil {
			return fmt.Errorf("link business customer: %w", err)
		}
		if err := s.coupons.IncrementUsedCount(txCtx, c.ID); err != nil {
			return fmt.Errorf("increment coupon used_count: %w", err)
		}

		result = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !replayed && s.wallet != nil {
		s.wallet.NotifyCustomerPassChanged(in.BusinessID, in.CustomerID, "", false)
	}
	return result, nil
}

// Revoke desactiva de forma idempotente un cupón perteneciente al negocio (RF10).
func (s *Service) Revoke(ctx context.Context, businessID, couponID, code string) (*domaincoupon.Coupon, error) {
	normalizedCode, err := normalizeLookupCode(couponID, code)
	if err != nil {
		return nil, err
	}

	c, err := s.coupons.GetByCodeOrID(ctx, businessID, strings.TrimSpace(couponID), normalizedCode)
	if err != nil {
		return nil, err
	}
	c.Revoke()
	if err := s.coupons.UpdateStatus(ctx, businessID, c.ID, c.Status); err != nil {
		return nil, fmt.Errorf("revoke coupon: %w", err)
	}
	if s.wallet != nil {
		if c.CustomerID != "" {
			s.wallet.NotifyCustomerPassChanged(c.BusinessID, c.CustomerID, "", false)
		} else if c.IsPublic {
			s.wallet.NotifyBusinessPassesChanged(c.BusinessID, false)
		}
	}
	return c, nil
}

func normalizeLookupCode(couponID, rawCode string) (string, error) {
	if strings.TrimSpace(couponID) != "" {
		return "", nil
	}
	code, err := domaincoupon.NewCode(rawCode)
	if err != nil {
		return "", err
	}
	return string(code), nil
}
