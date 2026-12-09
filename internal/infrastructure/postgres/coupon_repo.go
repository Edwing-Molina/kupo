package postgres

import (
	"context"
	"errors"
	"strings"

	"cupones-app/internal/application"
	"cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/vo"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CouponRepo persiste, bloquea y consulta cupones por negocio.
type CouponRepo struct {
	pool *pgxpool.Pool
}

// NewCouponRepo crea el repositorio PostgreSQL de cupones.
func NewCouponRepo(pool *pgxpool.Pool) *CouponRepo { return &CouponRepo{pool: pool} }

// Create inserta un cupón validando unicidad de código dentro del negocio.
func (r *CouponRepo) Create(ctx context.Context, c *coupon.Coupon) error {
	var custID *string
	if c.CustomerID != "" {
		v := c.CustomerID
		custID = &v
	}
	var discountVal *int64
	if c.DiscountType != coupon.DiscountFreeReward {
		v := c.DiscountValue
		discountVal = &v
	}
	var curr *string
	if c.Currency != "" {
		v := string(c.Currency)
		curr = &v
	}
	var title *string
	if c.RewardTitle != "" {
		v := c.RewardTitle
		title = &v
	}

	const q = `
		INSERT INTO coupons (
			id, business_id, customer_id, code, is_public, discount_type, discount_value,
			currency, reward_title, min_order_amount, max_discount_amount, max_uses,
			used_count, starts_at, expires_at, status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		c.ID, c.BusinessID, custID, string(c.Code), c.IsPublic, string(c.DiscountType), discountVal,
		curr, title, c.MinOrderAmount, c.MaxDiscountAmount, c.MaxUses,
		c.UsedCount, c.StartsAt.UTC(), c.ExpiresAt.UTC(), string(c.Status), c.CreatedAt.UTC(),
	)
	if isUniqueViolation(err, "uq_coupons_business_code") {
		return coupon.ErrCouponCodeAlreadyExists
	}
	return err
}

// GetByID obtiene un cupón por UUID estrictamente dentro del negocio.
func (r *CouponRepo) GetByID(ctx context.Context, businessID, couponID string) (*coupon.Coupon, error) {
	return r.GetByCodeOrID(ctx, businessID, couponID, "")
}

// ListByBusiness devuelve los cupones del negocio ordenados por fecha de creación descendente.
func (r *CouponRepo) ListByBusiness(ctx context.Context, businessID string) ([]*coupon.Coupon, error) {
	const q = `
		SELECT id, business_id, COALESCE(customer_id::text, ''), code, is_public, discount_type,
		       discount_value, currency, reward_title, min_order_amount, max_discount_amount,
		       max_uses, used_count, starts_at, expires_at, status, created_at
		FROM coupons
		WHERE business_id = $1
		ORDER BY created_at DESC
		LIMIT 100`
	rows, err := querier(ctx, r.pool).Query(ctx, q, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*coupon.Coupon
	for rows.Next() {
		c, err := scanCoupon(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetByCodeOrID busca un cupón por ID o por código normalizado dentro del negocio.
func (r *CouponRepo) GetByCodeOrID(ctx context.Context, businessID, couponID, code string) (*coupon.Coupon, error) {
	return r.findCoupon(ctx, businessID, couponID, code, false)
}

// GetForUpdate bloquea la fila del cupón (SELECT ... FOR UPDATE) dentro de una transacción.
func (r *CouponRepo) GetForUpdate(ctx context.Context, businessID, couponID, code string) (*coupon.Coupon, error) {
	return r.findCoupon(ctx, businessID, couponID, code, true)
}

func (r *CouponRepo) findCoupon(ctx context.Context, businessID, couponID, code string, forUpdate bool) (*coupon.Coupon, error) {
	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE"
	}

	var q string
	var arg string
	if couponID != "" {
		q = `SELECT id, business_id, COALESCE(customer_id::text, ''), code, is_public, discount_type,
		            discount_value, currency, reward_title, min_order_amount, max_discount_amount,
		            max_uses, used_count, starts_at, expires_at, status, created_at
		     FROM coupons
		     WHERE business_id = $1 AND id = $2::uuid` + lockClause
		arg = couponID
	} else {
		q = `SELECT id, business_id, COALESCE(customer_id::text, ''), code, is_public, discount_type,
		            discount_value, currency, reward_title, min_order_amount, max_discount_amount,
		            max_uses, used_count, starts_at, expires_at, status, created_at
		     FROM coupons
		     WHERE business_id = $1 AND code = $2` + lockClause
		arg = code
	}

	return scanCoupon(querier(ctx, r.pool).QueryRow(ctx, q, businessID, arg))
}

// IncrementUsedCount incrementa atómicamente used_count protegiendo max_uses en SQL.
func (r *CouponRepo) IncrementUsedCount(ctx context.Context, couponID string) error {
	const q = `UPDATE coupons SET used_count = used_count + 1 WHERE id = $1 AND used_count < max_uses`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, couponID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return coupon.ErrCouponExhausted
	}
	return nil
}

// UpdateStatus actualiza el estado del cupón (ACTIVE -> REVOKED).
func (r *CouponRepo) UpdateStatus(ctx context.Context, businessID, couponID string, status coupon.Status) error {
	const q = `UPDATE coupons SET status = $3 WHERE business_id = $1 AND id = $2`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, businessID, couponID, string(status))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return coupon.ErrCouponNotFound
	}
	return nil
}

func scanCoupon(row scanner) (*coupon.Coupon, error) {
	var c coupon.Coupon
	var code, discountType, status string
	var discountVal *int64
	var curr, title *string

	err := row.Scan(
		&c.ID, &c.BusinessID, &c.CustomerID, &code, &c.IsPublic, &discountType,
		&discountVal, &curr, &title, &c.MinOrderAmount, &c.MaxDiscountAmount,
		&c.MaxUses, &c.UsedCount, &c.StartsAt, &c.ExpiresAt, &status, &c.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, coupon.ErrCouponNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Code = coupon.Code(code)
	c.DiscountType = coupon.DiscountType(discountType)
	c.Status = coupon.Status(status)
	if discountVal != nil {
		c.DiscountValue = *discountVal
	}
	if curr != nil {
		c.Currency = vo.Currency(strings.TrimSpace(*curr))
	}
	if title != nil {
		c.RewardTitle = *title
	}
	c.StartsAt = c.StartsAt.UTC()
	c.ExpiresAt = c.ExpiresAt.UTC()
	c.CreatedAt = c.CreatedAt.UTC()
	return &c, nil
}

// RedemptionRepo persiste y verifica redenciones con idempotencia y límite de 1 uso por cliente.
type RedemptionRepo struct {
	pool *pgxpool.Pool
}

// NewRedemptionRepo crea el repositorio PostgreSQL de redenciones.
func NewRedemptionRepo(pool *pgxpool.Pool) *RedemptionRepo { return &RedemptionRepo{pool: pool} }

// GetByIdempotencyKey busca una redención previa por (business_id, idempotency_key); retorna (nil, nil) si no existe.
func (r *RedemptionRepo) GetByIdempotencyKey(ctx context.Context, businessID, key string) (*coupon.Redemption, error) {
	const q = `
		SELECT id, business_id, coupon_id, customer_id, redeemed_by_staff_id,
		       idempotency_key, order_amount, discount_amount, final_amount,
		       COALESCE(currency, ''), redeemed_at
		FROM redemptions
		WHERE business_id = $1 AND idempotency_key = $2`
	var rec coupon.Redemption
	var curr string
	err := querier(ctx, r.pool).QueryRow(ctx, q, businessID, key).Scan(
		&rec.ID, &rec.BusinessID, &rec.CouponID, &rec.CustomerID, &rec.RedeemedByStaffID,
		&rec.IdempotencyKey, &rec.OrderAmount, &rec.DiscountAmount, &rec.FinalAmount,
		&curr, &rec.RedeemedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rec.Currency = vo.Currency(strings.TrimSpace(curr))
	rec.RedeemedAt = rec.RedeemedAt.UTC()
	return &rec, nil
}

// HasCustomerRedeemed indica si el cliente ya consumió este cupón previamente.
func (r *RedemptionRepo) HasCustomerRedeemed(ctx context.Context, couponID, customerID string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM redemptions WHERE coupon_id = $1 AND customer_id = $2)`
	var exists bool
	err := querier(ctx, r.pool).QueryRow(ctx, q, couponID, customerID).Scan(&exists)
	return exists, err
}

// Create inserta una redención respetando UNIQUE (coupon_id, customer_id).
func (r *RedemptionRepo) Create(ctx context.Context, rec *coupon.Redemption) error {
	var curr *string
	if rec.Currency != "" {
		v := string(rec.Currency)
		curr = &v
	}
	const q = `
		INSERT INTO redemptions (
			id, business_id, coupon_id, customer_id, redeemed_by_staff_id,
			idempotency_key, order_amount, discount_amount, final_amount, currency, redeemed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		rec.ID, rec.BusinessID, rec.CouponID, rec.CustomerID, rec.RedeemedByStaffID,
		rec.IdempotencyKey, rec.OrderAmount, rec.DiscountAmount, rec.FinalAmount, curr, rec.RedeemedAt.UTC(),
	)
	if isUniqueViolation(err, "uq_redemptions_coupon_customer") {
		return coupon.ErrCouponAlreadyRedeemedByUser
	}
	if isUniqueViolation(err, "uq_redemptions_business_idempotency") {
		return application.ErrIdempotencyConflict
	}
	return err
}
