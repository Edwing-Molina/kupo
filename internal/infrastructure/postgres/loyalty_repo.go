package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cupones-app/internal/application"
	"cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LoyaltyRepo persiste programas de sellos y sellos individuales con locks transaccionales y FEFO/FIFO.
type LoyaltyRepo struct {
	pool *pgxpool.Pool
}

// NewLoyaltyRepo crea el repositorio PostgreSQL de lealtad.
func NewLoyaltyRepo(pool *pgxpool.Pool) *LoyaltyRepo { return &LoyaltyRepo{pool: pool} }

// Upsert crea o actualiza la configuración del programa de sellos del negocio (RF05).
func (r *LoyaltyRepo) Upsert(ctx context.Context, p *loyalty.Program) error {
	var rewardVal *int64
	if p.RewardType != loyalty.RewardFree {
		v := p.RewardValue
		rewardVal = &v
	}
	var rewardCurr *string
	if p.RewardCurrency != "" {
		c := string(p.RewardCurrency)
		rewardCurr = &c
	}
	var rewardTitle *string
	if p.RewardTitle != "" {
		t := p.RewardTitle
		rewardTitle = &t
	}
	var expVal *int
	var expUnit *string
	if p.StampExpiration != nil {
		v := p.StampExpiration.Value
		u := string(p.StampExpiration.Unit)
		expVal = &v
		expUnit = &u
	}

	const q = `
		INSERT INTO loyalty_programs (
			business_id, stamps_goal, reward_type, reward_value, reward_currency, reward_title,
			reward_valid_days, stamp_exp_value, stamp_exp_unit, max_stamps_per_day, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (business_id) DO UPDATE SET
			stamps_goal = EXCLUDED.stamps_goal,
			reward_type = EXCLUDED.reward_type,
			reward_value = EXCLUDED.reward_value,
			reward_currency = EXCLUDED.reward_currency,
			reward_title = EXCLUDED.reward_title,
			reward_valid_days = EXCLUDED.reward_valid_days,
			stamp_exp_value = EXCLUDED.stamp_exp_value,
			stamp_exp_unit = EXCLUDED.stamp_exp_unit,
			max_stamps_per_day = EXCLUDED.max_stamps_per_day,
			updated_at = EXCLUDED.updated_at`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		p.BusinessID, p.StampsGoal, string(p.RewardType), rewardVal, rewardCurr, rewardTitle,
		p.RewardValidDays, expVal, expUnit, p.MaxStampsPerDay, p.UpdatedAt.UTC(),
	)
	return err
}

// GetByBusinessID obtiene la configuración del programa de sellos de un negocio.
func (r *LoyaltyRepo) GetByBusinessID(ctx context.Context, businessID string) (*loyalty.Program, error) {
	const q = `
		SELECT business_id, stamps_goal, reward_type, reward_value, reward_currency, reward_title,
		       reward_valid_days, stamp_exp_value, stamp_exp_unit, max_stamps_per_day, updated_at
		FROM loyalty_programs
		WHERE business_id = $1`
	var p loyalty.Program
	var rewardType string
	var rewardVal *int64
	var rewardCurr, rewardTitle, expUnit *string
	var expVal *int

	err := querier(ctx, r.pool).QueryRow(ctx, q, businessID).Scan(
		&p.BusinessID, &p.StampsGoal, &rewardType, &rewardVal, &rewardCurr, &rewardTitle,
		&p.RewardValidDays, &expVal, &expUnit, &p.MaxStampsPerDay, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, loyalty.ErrLoyaltyProgramNotConfigured
	}
	if err != nil {
		return nil, err
	}

	p.RewardType = loyalty.RewardType(rewardType)
	if rewardVal != nil {
		p.RewardValue = *rewardVal
	}
	if rewardCurr != nil {
		p.RewardCurrency = vo.Currency(strings.TrimSpace(*rewardCurr))
	}
	if rewardTitle != nil {
		p.RewardTitle = *rewardTitle
	}
	if expVal != nil && expUnit != nil {
		p.StampExpiration = &loyalty.StampExpiration{Value: *expVal, Unit: loyalty.ExpirationUnit(*expUnit)}
	}
	p.UpdatedAt = p.UpdatedAt.UTC()
	return &p, nil
}

// LockCustomer adquiere un advisory lock transaccional canonicalizando ambos UUIDs en SQL (ADR 0002).
func (r *LoyaltyRepo) LockCustomer(ctx context.Context, businessID, customerID string) error {
	const q = `SELECT pg_advisory_xact_lock(hashtextextended($1::uuid::text || ':' || $2::uuid::text, 0))`
	_, err := querier(ctx, r.pool).Exec(ctx, q, businessID, customerID)
	return err
}

// GetByIdempotencyKey consulta un sello previo por (business_id, idempotency_key); retorna (nil, nil) si no existe.
func (r *LoyaltyRepo) GetByIdempotencyKey(ctx context.Context, businessID, key string) (*loyalty.Stamp, error) {
	const q = `
		SELECT id, business_id, customer_id, granted_by_staff_id, idempotency_key,
		       expires_at, consumed_at, reward_coupon_id, triggered_reward_coupon_id, created_at
		FROM stamps
		WHERE business_id = $1 AND idempotency_key = $2`
	st, err := scanStamp(querier(ctx, r.pool).QueryRow(ctx, q, businessID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return st, err
}

// CountInRange cuenta sellos otorgados en un rango UTC indexable [startUTC, endUTC).
func (r *LoyaltyRepo) CountInRange(ctx context.Context, businessID, customerID string, startUTC, endUTC time.Time) (int, error) {
	const q = `
		SELECT COUNT(*)
		FROM stamps
		WHERE business_id = $1 AND customer_id = $2 AND created_at >= $3 AND created_at < $4`
	var count int
	err := querier(ctx, r.pool).QueryRow(ctx, q, businessID, customerID, startUTC.UTC(), endUTC.UTC()).Scan(&count)
	return count, err
}

// Insert inserta un nuevo sello individual mapeando conflictos de idempotency_key.
func (r *LoyaltyRepo) Insert(ctx context.Context, s *loyalty.Stamp) error {
	const q = `
		INSERT INTO stamps (
			id, business_id, customer_id, granted_by_staff_id, idempotency_key,
			expires_at, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		s.ID, s.BusinessID, s.CustomerID, s.GrantedByStaffID, s.IdempotencyKey, s.ExpiresAt, s.CreatedAt.UTC(),
	)
	if isUniqueViolation(err, "uq_stamps_business_idempotency") {
		return application.ErrIdempotencyConflict
	}
	return err
}

// ListActive devuelve sellos no consumidos y vigentes ordenados FEFO/FIFO usando el índice parcial.
func (r *LoyaltyRepo) ListActive(ctx context.Context, businessID, customerID string, nowUTC time.Time) ([]loyalty.Stamp, error) {
	const q = `
		SELECT id, business_id, customer_id, granted_by_staff_id, idempotency_key,
		       expires_at, consumed_at, reward_coupon_id, triggered_reward_coupon_id, created_at
		FROM stamps
		WHERE business_id = $1 AND customer_id = $2
		  AND consumed_at IS NULL
		  AND (expires_at IS NULL OR expires_at > $3)
		ORDER BY expires_at ASC NULLS LAST, created_at ASC`
	rows, err := querier(ctx, r.pool).Query(ctx, q, businessID, customerID, nowUTC.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []loyalty.Stamp
	for rows.Next() {
		st, err := scanStamp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *st)
	}
	return out, rows.Err()
}

// MarkConsumed marca los sellos seleccionados como consumidos verificando atomicidad exacta de RowsAffected.
func (r *LoyaltyRepo) MarkConsumed(ctx context.Context, businessID string, stampIDs []string, consumedAt time.Time, rewardCouponID string) error {
	const q = `
		UPDATE stamps
		SET consumed_at = $2, reward_coupon_id = $3
		WHERE id = ANY($1::uuid[]) AND business_id = $4 AND consumed_at IS NULL`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, stampIDs, consumedAt.UTC(), rewardCouponID, businessID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != int64(len(stampIDs)) {
		return fmt.Errorf("expected to consume %d stamps, affected %d", len(stampIDs), tag.RowsAffected())
	}
	return nil
}

// SetTriggeredReward asocia el cupón emitido por la petición de un sello para replays idempotentes exactos.
func (r *LoyaltyRepo) SetTriggeredReward(ctx context.Context, stampID, rewardCouponID string) error {
	const q = `UPDATE stamps SET triggered_reward_coupon_id = $2 WHERE id = $1`
	_, err := querier(ctx, r.pool).Exec(ctx, q, stampID, rewardCouponID)
	return err
}

func scanStamp(row scanner) (*loyalty.Stamp, error) {
	var s loyalty.Stamp
	err := row.Scan(
		&s.ID, &s.BusinessID, &s.CustomerID, &s.GrantedByStaffID, &s.IdempotencyKey,
		&s.ExpiresAt, &s.ConsumedAt, &s.RewardCouponID, &s.TriggeredRewardCouponID, &s.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	s.CreatedAt = s.CreatedAt.UTC()
	return &s, nil
}
