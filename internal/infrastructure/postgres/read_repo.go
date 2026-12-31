package postgres

import (
	"context"
	"strings"
	"time"

	"cupones-app/internal/application/readmodels"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/customer"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadRepo implementa las consultas consolidadas de solo lectura para RF11 y RF12.
type ReadRepo struct {
	pool *pgxpool.Pool
}

// NewReadRepo construye el repositorio de consultas de lectura.
func NewReadRepo(pool *pgxpool.Pool) *ReadRepo { return &ReadRepo{pool: pool} }

// GetCustomerPortal obtiene QR personal, tarjetas de sellos, cupones personales + públicos de negocios vinculados e historial (RF11).
func (r *ReadRepo) GetCustomerPortal(ctx context.Context, customerID string, nowUTC time.Time) (readmodels.CustomerPortal, error) {
	cRepo := NewCustomerRepo(r.pool)
	c, err := cRepo.GetByID(ctx, customerID)
	if err != nil {
		return readmodels.CustomerPortal{}, customer.ErrCustomerNotFound
	}

	portal := readmodels.CustomerPortal{
		CustomerID:  c.ID,
		Name:        c.Name,
		Phone:       string(c.Phone),
		QRToken:     c.QRToken,
		StampCards:  []readmodels.StampCardView{},
		Coupons:     []readmodels.CustomerCouponView{},
		Redemptions: []readmodels.CustomerRedemptionView{},
	}

	const cardsQ = `
		SELECT b.id, b.name,
		       COALESCE(COUNT(s.id) FILTER (WHERE s.consumed_at IS NULL AND (s.expires_at IS NULL OR s.expires_at > $2)), 0)::int AS active_stamps,
		       lp.stamps_goal, lp.reward_type, COALESCE(lp.reward_title, ''),
		       COALESCE(b.logo_url, ''), COALESCE(b.brand_color, '#0F766E'),
		       b.latitude, b.longitude, COALESCE(b.address, ''), COALESCE(b.maps_url, '')
		FROM business_customers bc
		JOIN businesses b ON b.id = bc.business_id
		JOIN loyalty_programs lp ON lp.business_id = b.id
		LEFT JOIN stamps s ON s.business_id = b.id AND s.customer_id = bc.customer_id
		WHERE bc.customer_id = $1
		GROUP BY b.id, b.name, lp.stamps_goal, lp.reward_type, lp.reward_title,
		         b.logo_url, b.brand_color, b.latitude, b.longitude, b.address, b.maps_url
		ORDER BY b.name ASC`
	cardRows, err := r.pool.Query(ctx, cardsQ, customerID, nowUTC.UTC())
	if err != nil {
		return readmodels.CustomerPortal{}, err
	}
	defer cardRows.Close()
	for cardRows.Next() {
		var (
			card     readmodels.StampCardView
			lat, lng *float64
			rawMaps  string
		)
		if err := cardRows.Scan(
			&card.BusinessID, &card.BusinessName, &card.ActiveStamps, &card.StampsGoal,
			&card.RewardType, &card.RewardTitle, &card.LogoURL, &card.BrandColor,
			&lat, &lng, &card.Address, &rawMaps,
		); err != nil {
			return readmodels.CustomerPortal{}, err
		}
		if loc, locErr := business.NewLocationWithMapsURL(lat, lng, card.Address, "", rawMaps); locErr == nil && loc != nil {
			card.MapsURL = loc.EffectiveMapsURL()
		}
		portal.StampCards = append(portal.StampCards, card)
	}
	if err := cardRows.Err(); err != nil {
		return readmodels.CustomerPortal{}, err
	}

	const couponsQ = `
		SELECT c.id, c.business_id, b.name, c.code, (c.customer_id IS NOT NULL) AS is_personal,
		       c.discount_type, COALESCE(c.discount_value, 0), COALESCE(c.currency, ''),
		       COALESCE(c.reward_title, ''), c.min_order_amount, c.max_discount_amount, c.expires_at
		FROM coupons c
		JOIN businesses b ON b.id = c.business_id
		WHERE c.status = 'ACTIVE'
		  AND c.starts_at <= $2 AND c.expires_at > $2
		  AND c.used_count < c.max_uses
		  AND NOT EXISTS (SELECT 1 FROM redemptions red WHERE red.coupon_id = c.id AND red.customer_id = $1)
		  AND (
		      c.customer_id = $1
		      OR (
		          c.customer_id IS NULL AND c.is_public = TRUE
		          AND EXISTS (SELECT 1 FROM business_customers bc WHERE bc.business_id = c.business_id AND bc.customer_id = $1)
		      )
		  )
		ORDER BY c.expires_at ASC`
	cpnRows, err := r.pool.Query(ctx, couponsQ, customerID, nowUTC.UTC())
	if err != nil {
		return readmodels.CustomerPortal{}, err
	}
	defer cpnRows.Close()
	for cpnRows.Next() {
		var v readmodels.CustomerCouponView
		if err := cpnRows.Scan(
			&v.ID, &v.BusinessID, &v.BusinessName, &v.Code, &v.IsPersonal,
			&v.DiscountType, &v.DiscountValue, &v.Currency,
			&v.RewardTitle, &v.MinOrderAmount, &v.MaxDiscountAmount, &v.ExpiresAt,
		); err != nil {
			return readmodels.CustomerPortal{}, err
		}
		v.Currency = strings.TrimSpace(v.Currency)
		v.ExpiresAt = v.ExpiresAt.UTC()
		portal.Coupons = append(portal.Coupons, v)
	}
	if err := cpnRows.Err(); err != nil {
		return readmodels.CustomerPortal{}, err
	}

	const redQ = `
		SELECT r.id, b.name, c.code, r.order_amount, r.discount_amount, r.final_amount, COALESCE(r.currency, ''), r.redeemed_at
		FROM redemptions r
		JOIN businesses b ON b.id = r.business_id
		JOIN coupons c ON c.id = r.coupon_id
		WHERE r.customer_id = $1
		ORDER BY r.redeemed_at DESC
		LIMIT 50`
	redRows, err := r.pool.Query(ctx, redQ, customerID)
	if err != nil {
		return readmodels.CustomerPortal{}, err
	}
	defer redRows.Close()
	for redRows.Next() {
		var v readmodels.CustomerRedemptionView
		if err := redRows.Scan(&v.ID, &v.BusinessName, &v.CouponCode, &v.OrderAmount, &v.DiscountAmount, &v.FinalAmount, &v.Currency, &v.RedeemedAt); err != nil {
			return readmodels.CustomerPortal{}, err
		}
		v.Currency = strings.TrimSpace(v.Currency)
		v.RedeemedAt = v.RedeemedAt.UTC()
		portal.Redemptions = append(portal.Redemptions, v)
	}
	return portal, redRows.Err()
}

// GetBusinessSummary consulta métricas agregadas y redenciones paginadas de un negocio (RF12).
func (r *ReadRepo) GetBusinessSummary(ctx context.Context, businessID string, limit, offset int, couponCode string) (readmodels.BusinessSummary, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	summary := readmodels.BusinessSummary{
		Redemptions: []readmodels.BusinessRedemptionItem{},
		Limit:       limit,
		Offset:      offset,
	}

	const metricsQ = `
		SELECT
			(SELECT COUNT(*)::int FROM stamps WHERE business_id = $1),
			(SELECT COUNT(*)::int FROM coupons WHERE business_id = $1),
			(SELECT COUNT(*)::int FROM coupons WHERE business_id = $1 AND status = 'ACTIVE'),
			(SELECT COUNT(*)::int FROM redemptions WHERE business_id = $1)`
	if err := r.pool.QueryRow(ctx, metricsQ, businessID).Scan(
		&summary.TotalStampsGranted,
		&summary.TotalCoupons,
		&summary.ActiveCoupons,
		&summary.TotalRedemptions,
	); err != nil {
		return readmodels.BusinessSummary{}, err
	}

	codeFilter := strings.ToUpper(strings.TrimSpace(couponCode))
	const countQ = `
		SELECT COUNT(*)::int
		FROM redemptions r
		JOIN coupons c ON c.id = r.coupon_id
		WHERE r.business_id = $1 AND ($2 = '' OR c.code = $2)`
	if err := r.pool.QueryRow(ctx, countQ, businessID, codeFilter).Scan(&summary.Total); err != nil {
		return readmodels.BusinessSummary{}, err
	}

	const listQ = `
		SELECT r.id, c.code, cu.name, cu.phone, su.name,
		       r.order_amount, r.discount_amount, r.final_amount, COALESCE(r.currency, ''), r.redeemed_at
		FROM redemptions r
		JOIN coupons c ON c.id = r.coupon_id
		JOIN customers cu ON cu.id = r.customer_id
		JOIN staff_users su ON su.id = r.redeemed_by_staff_id
		WHERE r.business_id = $1 AND ($2 = '' OR c.code = $2)
		ORDER BY r.redeemed_at DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.pool.Query(ctx, listQ, businessID, codeFilter, limit, offset)
	if err != nil {
		return readmodels.BusinessSummary{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item readmodels.BusinessRedemptionItem
		if err := rows.Scan(
			&item.ID, &item.CouponCode, &item.CustomerName, &item.CustomerPhone, &item.StaffName,
			&item.OrderAmount, &item.DiscountAmount, &item.FinalAmount, &item.Currency, &item.RedeemedAt,
		); err != nil {
			return readmodels.BusinessSummary{}, err
		}
		item.Currency = strings.TrimSpace(item.Currency)
		item.RedeemedAt = item.RedeemedAt.UTC()
		summary.Redemptions = append(summary.Redemptions, item)
	}
	return summary, rows.Err()
}
