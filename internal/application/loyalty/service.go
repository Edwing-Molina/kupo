// Package loyalty implementa la configuración del programa de sellos y el otorgamiento atómico/idempotente de visitas (RF05, RF06).
package loyalty

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cupones-app/internal/application"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/clock"
	"cupones-app/internal/domain/coupon"
	domainloyalty "cupones-app/internal/domain/loyalty"
)

// BusinessFinder obtiene el negocio (incluyendo su zona horaria IANA).
type BusinessFinder interface {
	GetByID(ctx context.Context, businessID string) (*business.Business, error)
}

// ProgramRepository persiste y consulta la configuración de sellos de un negocio.
type ProgramRepository interface {
	Upsert(ctx context.Context, p *domainloyalty.Program) error
	GetByBusinessID(ctx context.Context, businessID string) (*domainloyalty.Program, error)
}

// StampRepository gestiona bloqueos, idempotencia, inserción y consumo FEFO de sellos.
type StampRepository interface {
	LockCustomer(ctx context.Context, businessID, customerID string) error
	GetByIdempotencyKey(ctx context.Context, businessID, key string) (*domainloyalty.Stamp, error)
	CountInRange(ctx context.Context, businessID, customerID string, startUTC, endUTC time.Time) (int, error)
	Insert(ctx context.Context, s *domainloyalty.Stamp) error
	ListActive(ctx context.Context, businessID, customerID string, nowUTC time.Time) ([]domainloyalty.Stamp, error)
	MarkConsumed(ctx context.Context, businessID string, stampIDs []string, consumedAt time.Time, rewardCouponID string) error
	SetTriggeredReward(ctx context.Context, stampID, rewardCouponID string) error
}

// RewardCouponRepository persiste y consulta cupones personales de recompensa.
type RewardCouponRepository interface {
	Create(ctx context.Context, c *coupon.Coupon) error
	GetByID(ctx context.Context, businessID, couponID string) (*coupon.Coupon, error)
}

// BusinessLinker vincula al cliente con el negocio en business_customers.
type BusinessLinker interface {
	LinkCustomer(ctx context.Context, businessID, customerID string) error
}

// WalletNotifier notifica cambios de sellos/programa a pases Wallet sin acoplar paquetes de aplicación.
type WalletNotifier interface {
	NotifyCustomerPassChanged(businessID, customerID, message string, notifyPush bool)
	NotifyBusinessPassesChanged(businessID string, updateClassOnly bool)
}

// Service orquesta los casos de uso del programa de lealtad por sellos.
type Service struct {
	tx         application.TxManager
	businesses BusinessFinder
	programs   ProgramRepository
	stamps     StampRepository
	coupons    RewardCouponRepository
	linker     BusinessLinker
	clk        clock.Clock
	ids        clock.IDGenerator
	tokens     clock.TokenGenerator
	wallet     WalletNotifier
}

// SetWalletNotifier inyecta opcionalmente el notificador de pases Wallet (RF18).
func (s *Service) SetWalletNotifier(w WalletNotifier) {
	s.wallet = w
}

// NewService construye el servicio de aplicación de lealtad.
func NewService(
	tx application.TxManager,
	businesses BusinessFinder,
	programs ProgramRepository,
	stamps StampRepository,
	coupons RewardCouponRepository,
	linker BusinessLinker,
	clk clock.Clock,
	ids clock.IDGenerator,
	tokens clock.TokenGenerator,
) *Service {
	return &Service{
		tx:         tx,
		businesses: businesses,
		programs:   programs,
		stamps:     stamps,
		coupons:    coupons,
		linker:     linker,
		clk:        clk,
		ids:        ids,
		tokens:     tokens,
	}
}

// ConfigureProgram crea o actualiza el programa de sellos del negocio (RF05).
func (s *Service) ConfigureProgram(ctx context.Context, params domainloyalty.ProgramParams) (*domainloyalty.Program, error) {
	prog, err := domainloyalty.NewProgram(params, s.clk.Now().UTC())
	if err != nil {
		return nil, err
	}
	if err := s.programs.Upsert(ctx, prog); err != nil {
		return nil, fmt.Errorf("upsert loyalty program: %w", err)
	}
	if s.wallet != nil {
		// StampsGoal y RewardSummary viven en LoyaltyObject de Google Wallet, por lo que sincronizamos objetos también (H2).
		s.wallet.NotifyBusinessPassesChanged(prog.BusinessID, false)
	}
	return prog, nil
}

// GrantStampInput contiene los datos necesarios para otorgar un sello en mostrador (RF06).
type GrantStampInput struct {
	BusinessID     string
	CustomerID     string
	StaffID        string
	IdempotencyKey string
}

// GrantStampOutput devuelve el resultado del otorgamiento de sello, incluyendo el cupón emitido si alcanzó la meta.
type GrantStampOutput struct {
	Stamp        *domainloyalty.Stamp
	ActiveStamps int
	StampsGoal   int
	RewardCoupon *coupon.Coupon
}

// GrantStamp registra un sello de forma atómica e idempotente, valida límite diario en zona horaria del negocio
// y emite automáticamente un cupón de recompensa consumiendo los sellos más próximos a vencer (FEFO/FIFO).
func (s *Service) GrantStamp(ctx context.Context, in GrantStampInput) (GrantStampOutput, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" {
		return GrantStampOutput{}, application.ErrMissingIdempotencyKey
	}

	var (
		out      GrantStampOutput
		replayed bool
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stamps.LockCustomer(txCtx, in.BusinessID, in.CustomerID); err != nil {
			return fmt.Errorf("lock customer loyalty: %w", err)
		}

		prog, err := s.programs.GetByBusinessID(txCtx, in.BusinessID)
		if err != nil {
			return err
		}

		now := s.clk.Now().UTC()

		// Verificación de idempotencia dentro del lock (nil, nil indica que no existe registro previo).
		existing, err := s.stamps.GetByIdempotencyKey(txCtx, in.BusinessID, key)
		if err != nil {
			return fmt.Errorf("lookup stamp idempotency key: %w", err)
		}
		if existing != nil {
			if existing.CustomerID != in.CustomerID {
				return application.ErrIdempotencyConflict
			}
			active, err := s.stamps.ListActive(txCtx, in.BusinessID, in.CustomerID, now)
			if err != nil {
				return fmt.Errorf("list active stamps on replay: %w", err)
			}
			var reward *coupon.Coupon
			if existing.TriggeredRewardCouponID != nil {
				reward, err = s.coupons.GetByID(txCtx, in.BusinessID, *existing.TriggeredRewardCouponID)
				if err != nil {
					return fmt.Errorf("get triggered reward coupon: %w", err)
				}
			}
			out = GrantStampOutput{
				Stamp:        existing,
				ActiveStamps: len(active),
				StampsGoal:   prog.StampsGoal,
				RewardCoupon: reward,
			}
			replayed = true
			return nil
		}

		// Validar límite diario en zona horaria IANA del negocio.
		if prog.MaxStampsPerDay != nil {
			biz, err := s.businesses.GetByID(txCtx, in.BusinessID)
			if err != nil {
				return fmt.Errorf("get business timezone: %w", err)
			}
			dayStart, dayEnd, err := biz.LocalDayRangeUTC(now)
			if err != nil {
				return err
			}
			todayCount, err := s.stamps.CountInRange(txCtx, in.BusinessID, in.CustomerID, dayStart, dayEnd)
			if err != nil {
				return fmt.Errorf("count daily stamps: %w", err)
			}
			if todayCount >= *prog.MaxStampsPerDay {
				return domainloyalty.ErrStampDailyLimitReached
			}
		}

		if err := s.linker.LinkCustomer(txCtx, in.BusinessID, in.CustomerID); err != nil {
			return fmt.Errorf("link business customer: %w", err)
		}

		stampID, err := s.ids.NewID()
		if err != nil {
			return fmt.Errorf("generate stamp id: %w", err)
		}

		var expiresAt *time.Time
		if prog.StampExpiration != nil {
			exp := prog.StampExpiration.CalculateExpiresAt(now)
			expiresAt = &exp
		}

		newStamp := &domainloyalty.Stamp{
			ID:               stampID,
			BusinessID:       in.BusinessID,
			CustomerID:       in.CustomerID,
			GrantedByStaffID: in.StaffID,
			IdempotencyKey:   key,
			ExpiresAt:        expiresAt,
			CreatedAt:        now,
		}
		if err := s.stamps.Insert(txCtx, newStamp); err != nil {
			return fmt.Errorf("insert stamp: %w", err)
		}

		activeStamps, err := s.stamps.ListActive(txCtx, in.BusinessID, in.CustomerID, now)
		if err != nil {
			return fmt.Errorf("list active stamps: %w", err)
		}

		consumed, remaining, reached := domainloyalty.SelectStampsForReward(activeStamps, prog.StampsGoal, now)
		if !reached {
			out = GrantStampOutput{
				Stamp:        newStamp,
				ActiveStamps: len(remaining),
				StampsGoal:   prog.StampsGoal,
			}
			return nil
		}

		rewardCoupon, err := s.buildRewardCoupon(prog, in.CustomerID, now)
		if err != nil {
			return err
		}
		if err := s.coupons.Create(txCtx, rewardCoupon); err != nil {
			return fmt.Errorf("create reward coupon: %w", err)
		}

		consumedIDs := make([]string, len(consumed))
		for i, st := range consumed {
			consumedIDs[i] = st.ID
		}
		if err := s.stamps.MarkConsumed(txCtx, in.BusinessID, consumedIDs, now, rewardCoupon.ID); err != nil {
			return fmt.Errorf("mark consumed stamps: %w", err)
		}
		if err := s.stamps.SetTriggeredReward(txCtx, newStamp.ID, rewardCoupon.ID); err != nil {
			return fmt.Errorf("set triggered reward: %w", err)
		}
		newStamp.TriggeredRewardCouponID = &rewardCoupon.ID

		out = GrantStampOutput{
			Stamp:        newStamp,
			ActiveStamps: len(remaining),
			StampsGoal:   prog.StampsGoal,
			RewardCoupon: rewardCoupon,
		}
		return nil
	})
	if err != nil {
		return GrantStampOutput{}, err
	}
	if !replayed && s.wallet != nil {
		msg := fmt.Sprintf("Ahora tienes %d/%d sellos", out.ActiveStamps, out.StampsGoal)
		if out.RewardCoupon != nil {
			msg = fmt.Sprintf("¡Meta alcanzada! Ganaste el cupón %s", out.RewardCoupon.Code)
		}
		s.wallet.NotifyCustomerPassChanged(in.BusinessID, in.CustomerID, msg, true)
	}
	return out, nil
}

func (s *Service) buildRewardCoupon(prog *domainloyalty.Program, customerID string, now time.Time) (*coupon.Coupon, error) {
	couponID, err := s.ids.NewID()
	if err != nil {
		return nil, fmt.Errorf("generate reward coupon id: %w", err)
	}
	suffix, err := s.tokens.NewToken(8)
	if err != nil {
		return nil, fmt.Errorf("generate reward coupon code: %w", err)
	}

	var discountType coupon.DiscountType
	switch prog.RewardType {
	case domainloyalty.RewardPercentage:
		discountType = coupon.DiscountPercentage
	case domainloyalty.RewardFixedAmount:
		discountType = coupon.DiscountFixedAmount
	case domainloyalty.RewardFree:
		discountType = coupon.DiscountFreeReward
	default:
		return nil, errors.New("unsupported reward type")
	}

	return coupon.New(coupon.CreateParams{
		ID:            couponID,
		BusinessID:    prog.BusinessID,
		CustomerID:    customerID,
		Code:          "RWD-" + suffix,
		IsPublic:      false,
		DiscountType:  discountType,
		DiscountValue: prog.RewardValue,
		Currency:      prog.RewardCurrency,
		RewardTitle:   prog.RewardTitle,
		MaxUses:       1,
		StartsAt:      now,
		ExpiresAt:     now.AddDate(0, 0, prog.RewardValidDays),
	}, now)
}
