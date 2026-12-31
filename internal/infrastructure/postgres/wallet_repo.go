package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	appwallet "cupones-app/internal/application/wallet"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WalletRepo implementa todos los puertos de persistencia y lectura del módulo Wallet sobre PostgreSQL (ADR 0008).
type WalletRepo struct {
	pool *pgxpool.Pool
}

// NewWalletRepo construye el repositorio PostgreSQL para Apple/Google Wallet.
func NewWalletRepo(pool *pgxpool.Pool) *WalletRepo {
	return &WalletRepo{pool: pool}
}

// UpsertPass crea o reutiliza de forma idempotente un pase por (business_id, customer_id, platform).
func (r *WalletRepo) UpsertPass(ctx context.Context, p *domainwallet.Pass) (*domainwallet.Pass, error) {
	const q = `
		INSERT INTO wallet_passes (
			id, business_id, customer_id, platform, serial_number,
			auth_token_salt, google_object_id, last_event_message, updated_at, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (business_id, customer_id, platform)
		DO UPDATE SET business_id = wallet_passes.business_id
		RETURNING id, business_id, customer_id, platform, serial_number,
		          auth_token_salt, google_object_id, last_event_message, updated_at, created_at`

	var googleObj *string
	if p.GoogleObjectID != "" {
		v := p.GoogleObjectID
		googleObj = &v
	}

	return scanWalletPass(querier(ctx, r.pool).QueryRow(ctx, q,
		p.ID, p.BusinessID, p.CustomerID, string(p.Platform), p.SerialNumber,
		p.AuthTokenSalt, googleObj, p.LastEventMessage, p.UpdatedAt.UTC().Truncate(time.Second), p.CreatedAt.UTC(),
	))
}

// GetBySerial busca un pase Wallet por su serial_number UUID v4.
func (r *WalletRepo) GetBySerial(ctx context.Context, serial string) (*domainwallet.Pass, error) {
	const q = `
		SELECT id, business_id, customer_id, platform, serial_number,
		       auth_token_salt, google_object_id, last_event_message, updated_at, created_at
		FROM wallet_passes
		WHERE serial_number = $1`
	return scanWalletPass(querier(ctx, r.pool).QueryRow(ctx, q, serial))
}

// TouchPass actualiza updated_at y, si eventMsg no está vacío, last_event_message para activar changeMessage.
func (r *WalletRepo) TouchPass(ctx context.Context, passID, eventMsg string, now time.Time) error {
	const q = `
		UPDATE wallet_passes
		SET updated_at = $2,
		    last_event_message = CASE WHEN $3 <> '' THEN $3 ELSE last_event_message END
		WHERE id = $1`
	_, err := querier(ctx, r.pool).Exec(ctx, q, passID, now.UTC().Truncate(time.Second), eventMsg)
	return err
}

// ListActivePassesByCustomer lista pases activos de un cliente en un negocio (Apple con >=1 device o Google emitido).
func (r *WalletRepo) ListActivePassesByCustomer(ctx context.Context, businessID, customerID string) ([]domainwallet.Pass, error) {
	const q = `
		SELECT wp.id, wp.business_id, wp.customer_id, wp.platform, wp.serial_number,
		       wp.auth_token_salt, wp.google_object_id, wp.last_event_message, wp.updated_at, wp.created_at
		FROM wallet_passes wp
		WHERE wp.business_id = $1
		  AND wp.customer_id = $2
		  AND (
		      wp.platform = 'GOOGLE'
		      OR EXISTS (SELECT 1 FROM apple_pass_registrations apr WHERE apr.wallet_pass_id = wp.id)
		  )`
	return r.queryPasses(ctx, q, businessID, customerID)
}

// ListActivePassesByBusiness lista hasta `limit` pases activos de un negocio para fan-out acotado (RF18).
func (r *WalletRepo) ListActivePassesByBusiness(ctx context.Context, businessID string, limit int) ([]domainwallet.Pass, error) {
	const q = `
		SELECT wp.id, wp.business_id, wp.customer_id, wp.platform, wp.serial_number,
		       wp.auth_token_salt, wp.google_object_id, wp.last_event_message, wp.updated_at, wp.created_at
		FROM wallet_passes wp
		WHERE wp.business_id = $1
		  AND (
		      wp.platform = 'GOOGLE'
		      OR EXISTS (SELECT 1 FROM apple_pass_registrations apr WHERE apr.wallet_pass_id = wp.id)
		  )
		ORDER BY wp.updated_at DESC
		LIMIT $2`
	return r.queryPasses(ctx, q, businessID, limit)
}

// RegisterAppleDevice registra o actualiza un dispositivo iOS bajo bloqueo FOR UPDATE respetando maxDevices (10).
func (r *WalletRepo) RegisterAppleDevice(ctx context.Context, passID, deviceID, pushToken string, maxDevices int, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin register apple device tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE`, passID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, domainwallet.ErrWalletPassNotFound
		}
		return false, err
	}

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM apple_pass_registrations
			WHERE wallet_pass_id = $1 AND device_library_id = $2
		)`, passID, deviceID).Scan(&exists); err != nil {
		return false, err
	}

	ts := now.UTC()
	if exists {
		if _, err := tx.Exec(ctx, `
			UPDATE apple_pass_registrations
			SET push_token = $3, updated_at = $4
			WHERE wallet_pass_id = $1 AND device_library_id = $2`,
			passID, deviceID, pushToken, ts,
		); err != nil {
			return false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return false, nil
	}

	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM apple_pass_registrations WHERE wallet_pass_id = $1`, passID).Scan(&count); err != nil {
		return false, err
	}
	if count >= maxDevices {
		return false, domainwallet.ErrWalletDeviceLimitReached
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO apple_pass_registrations (wallet_pass_id, device_library_id, push_token, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)`,
		passID, deviceID, pushToken, ts,
	); err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// UnregisterAppleDevice elimina el registro de un dispositivo para un pase Apple.
func (r *WalletRepo) UnregisterAppleDevice(ctx context.Context, passID, deviceID string) error {
	_, err := querier(ctx, r.pool).Exec(ctx,
		`DELETE FROM apple_pass_registrations WHERE wallet_pass_id = $1 AND device_library_id = $2`,
		passID, deviceID,
	)
	return err
}

// DeleteAppleDeviceByPushToken depura un token push obsoleto tras recibir 410 Unregistered desde APNs.
func (r *WalletRepo) DeleteAppleDeviceByPushToken(ctx context.Context, passID, pushToken string) error {
	_, err := querier(ctx, r.pool).Exec(ctx,
		`DELETE FROM apple_pass_registrations WHERE wallet_pass_id = $1 AND push_token = $2`,
		passID, pushToken,
	)
	return err
}

// ListApplePushTokens devuelve los pushToken registrados para un pase Apple.
func (r *WalletRepo) ListApplePushTokens(ctx context.Context, passID string) ([]string, error) {
	rows, err := querier(ctx, r.pool).Query(ctx,
		`SELECT push_token FROM apple_pass_registrations WHERE wallet_pass_id = $1`,
		passID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []string
	for rows.Next() {
		var tok string
		if err := rows.Scan(&tok); err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
	}
	return tokens, rows.Err()
}

// ListUpdatedSerialsForDevice retorna los serialNumbers actualizados de un dispositivo iOS (RF17).
func (r *WalletRepo) ListUpdatedSerialsForDevice(ctx context.Context, deviceID string, since *time.Time) ([]string, time.Time, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if since != nil {
		rows, err = querier(ctx, r.pool).Query(ctx, `
			SELECT wp.serial_number::text, wp.updated_at
			FROM apple_pass_registrations apr
			JOIN wallet_passes wp ON wp.id = apr.wallet_pass_id
			WHERE apr.device_library_id = $1
			  AND wp.platform = 'APPLE'
			  AND date_trunc('second', wp.updated_at) > date_trunc('second', $2::timestamptz)
			ORDER BY wp.updated_at ASC`, deviceID, since.UTC())
	} else {
		rows, err = querier(ctx, r.pool).Query(ctx, `
			SELECT wp.serial_number::text, wp.updated_at
			FROM apple_pass_registrations apr
			JOIN wallet_passes wp ON wp.id = apr.wallet_pass_id
			WHERE apr.device_library_id = $1
			  AND wp.platform = 'APPLE'
			ORDER BY wp.updated_at ASC`, deviceID)
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()

	var (
		serials    []string
		maxUpdated time.Time
	)
	for rows.Next() {
		var (
			serial string
			upd    time.Time
		)
		if err := rows.Scan(&serial, &upd); err != nil {
			return nil, time.Time{}, err
		}
		upd = upd.UTC()
		serials = append(serials, serial)
		if upd.After(maxUpdated) {
			maxUpdated = upd
		}
	}
	return serials, maxUpdated, rows.Err()
}

// ReserveGooglePushQuota reserva atómicamente 1 slot de la cuota 3 push / 24h bajo FOR UPDATE (RF18).
func (r *WalletRepo) ReserveGooglePushQuota(ctx context.Context, passID, reason string, maxPer24h int, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE`, passID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, domainwallet.ErrWalletPassNotFound
		}
		return false, err
	}

	cutoff := now.UTC().Add(-24 * time.Hour)
	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM wallet_push_quota_logs
		WHERE wallet_pass_id = $1 AND created_at > $2`, passID, cutoff).Scan(&count); err != nil {
		return false, err
	}
	if count >= maxPer24h {
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_push_quota_logs (id, wallet_pass_id, reason, created_at)
		VALUES ($1, $2, $3, $4)`, uuid.NewString(), passID, reason, now.UTC()); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// ListExpiringCandidates consulta hasta batchSize pares (pase activo, cupón elegible por vencer) para RF19.
func (r *WalletRepo) ListExpiringCandidates(ctx context.Context, now time.Time, window time.Duration, batchSize int) ([]appwallet.ExpiringCandidate, error) {
	nowUTC := now.UTC()
	horizonUTC := nowUTC.Add(window)

	const q = `
		SELECT wp.id, wp.business_id, wp.customer_id, wp.platform, wp.serial_number,
		       wp.auth_token_salt, wp.google_object_id, wp.last_event_message, wp.updated_at, wp.created_at,
		       c.id, c.code, c.discount_type, COALESCE(c.discount_value, 0), COALESCE(c.currency, ''),
		       COALESCE(c.reward_title, ''), b.name, c.expires_at
		FROM wallet_passes wp
		JOIN businesses b ON b.id = wp.business_id
		JOIN coupons c ON c.business_id = wp.business_id
		WHERE c.status = 'ACTIVE'
		  AND c.starts_at <= $1
		  AND c.expires_at > $1
		  AND c.expires_at <= $2
		  AND c.used_count < c.max_uses
		  AND (c.customer_id = wp.customer_id OR (c.customer_id IS NULL AND c.is_public = TRUE))
		  AND (
		      wp.platform = 'GOOGLE'
		      OR EXISTS (SELECT 1 FROM apple_pass_registrations apr WHERE apr.wallet_pass_id = wp.id)
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM redemptions r
		      WHERE r.coupon_id = c.id AND r.customer_id = wp.customer_id
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM wallet_notifications wn
		      WHERE wn.wallet_pass_id = wp.id
		        AND wn.coupon_id = c.id
		        AND wn.notification_type = 'COUPON_EXPIRING'
		  )
		ORDER BY c.expires_at ASC
		LIMIT $3`

	rows, err := querier(ctx, r.pool).Query(ctx, q, nowUTC, horizonUTC, batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []appwallet.ExpiringCandidate
	for rows.Next() {
		var (
			p            domainwallet.Pass
			platform     string
			googleObj    *string
			couponID     string
			couponCode   string
			discountType string
			discountVal  int64
			currency     string
			rewardTitle  string
			bizName      string
			expiresAt    time.Time
		)
		if err := rows.Scan(
			&p.ID, &p.BusinessID, &p.CustomerID, &platform, &p.SerialNumber,
			&p.AuthTokenSalt, &googleObj, &p.LastEventMessage, &p.UpdatedAt, &p.CreatedAt,
			&couponID, &couponCode, &discountType, &discountVal, &currency, &rewardTitle, &bizName, &expiresAt,
		); err != nil {
			return nil, err
		}
		p.Platform = domainwallet.Platform(platform)
		if googleObj != nil {
			p.GoogleObjectID = *googleObj
		}
		p.UpdatedAt = p.UpdatedAt.UTC()
		p.CreatedAt = p.CreatedAt.UTC()
		out = append(out, appwallet.ExpiringCandidate{
			Pass:         p,
			CouponID:     couponID,
			CouponCode:   couponCode,
			BenefitLabel: formatCouponBenefit(discountType, discountVal, strings.TrimSpace(currency), rewardTitle),
			BusinessName: bizName,
			ExpiresAt:    expiresAt.UTC(),
		})
	}
	return out, rows.Err()
}

// ClaimExpiryNotification reclama atómicamente en 1 sola TX FOR UPDATE el aviso de vencimiento + cuota Google (ADR 0008).
func (r *WalletRepo) ClaimExpiryNotification(
	ctx context.Context,
	passID, couponID string,
	reserveGoogleQuota bool,
	maxPer24h int,
	now time.Time,
) (appwallet.ClaimResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return appwallet.ClaimResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM wallet_passes WHERE id = $1 FOR UPDATE`, passID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appwallet.ClaimResult{}, domainwallet.ErrWalletPassNotFound
		}
		return appwallet.ClaimResult{}, err
	}

	ts := now.UTC()
	newNotifID := uuid.NewString()
	var insertedID string
	err = tx.QueryRow(ctx, `
		INSERT INTO wallet_notifications (id, wallet_pass_id, coupon_id, notification_type, status, created_at)
		VALUES ($1, $2, $3, 'COUPON_EXPIRING', 'PENDING', $4)
		ON CONFLICT (wallet_pass_id, coupon_id, notification_type) DO NOTHING
		RETURNING id`,
		newNotifID, passID, couponID, ts,
	).Scan(&insertedID)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Commit(ctx)
		return appwallet.ClaimResult{Outcome: appwallet.ClaimDuplicate}, nil
	}
	if err != nil {
		return appwallet.ClaimResult{}, err
	}

	if reserveGoogleQuota {
		cutoff := ts.Add(-24 * time.Hour)
		var count int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM wallet_push_quota_logs
			WHERE wallet_pass_id = $1 AND created_at > $2`, passID, cutoff).Scan(&count); err != nil {
			return appwallet.ClaimResult{}, err
		}
		if count >= maxPer24h {
			// Rollback explícito revierte el INSERT en wallet_notifications para permitir reevaluación futura.
			return appwallet.ClaimResult{Outcome: appwallet.ClaimQuotaExceeded}, nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_push_quota_logs (id, wallet_pass_id, reason, created_at)
			VALUES ($1, $2, 'coupon_expiring', $3)`, uuid.NewString(), passID, ts); err != nil {
			return appwallet.ClaimResult{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return appwallet.ClaimResult{}, err
	}
	return appwallet.ClaimResult{
		Outcome:        appwallet.ClaimClaimed,
		NotificationID: insertedID,
	}, nil
}

// MarkExpiryNotificationStatus marca una notificación reclamada como SENT o FAILED (at-most-once).
func (r *WalletRepo) MarkExpiryNotificationStatus(ctx context.Context, notifID string, status domainwallet.NotificationStatus, now time.Time) error {
	var sentAt *time.Time
	if status == domainwallet.NotificationSent {
		ts := now.UTC()
		sentAt = &ts
	}
	_, err := querier(ctx, r.pool).Exec(ctx, `
		UPDATE wallet_notifications
		SET status = $2, sent_at = COALESCE($3, sent_at)
		WHERE id = $1`, notifID, string(status), sentAt)
	return err
}

// GetPassSnapshot construye el snapshot proyectado del cliente en un negocio verificando membresía primero (RF15/RF16).
func (r *WalletRepo) GetPassSnapshot(ctx context.Context, businessID, customerID string, now time.Time) (domainwallet.PassSnapshot, error) {
	nowUTC := now.UTC()

	var enrolled bool
	if err := querier(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM business_customers
			WHERE business_id = $1 AND customer_id = $2
		)`, businessID, customerID).Scan(&enrolled); err != nil {
		return domainwallet.PassSnapshot{}, err
	}
	if !enrolled {
		return domainwallet.PassSnapshot{}, appwallet.ErrCustomerNotEnrolledInBusiness
	}

	snap, err := r.GetBusinessClassSnapshot(ctx, businessID, nowUTC)
	if err != nil {
		return domainwallet.PassSnapshot{}, err
	}

	if err := querier(ctx, r.pool).QueryRow(ctx, `
		SELECT name, qr_token::text FROM customers WHERE id = $1`, customerID).Scan(&snap.CustomerName, &snap.CustomerQRToken); err != nil {
		return domainwallet.PassSnapshot{}, err
	}
	snap.CustomerID = customerID

	if err := querier(ctx, r.pool).QueryRow(ctx, `
		SELECT COUNT(*) FROM stamps
		WHERE business_id = $1
		  AND customer_id = $2
		  AND consumed_at IS NULL
		  AND (expires_at IS NULL OR expires_at > $3)`, businessID, customerID, nowUTC).Scan(&snap.ActiveStamps); err != nil {
		return domainwallet.PassSnapshot{}, err
	}

	rows, err := querier(ctx, r.pool).Query(ctx, `
		SELECT c.id, c.code, (c.customer_id IS NOT NULL) AS is_personal,
		       c.discount_type, COALESCE(c.discount_value, 0), COALESCE(c.currency, ''),
		       COALESCE(c.reward_title, ''), c.expires_at
		FROM coupons c
		WHERE c.business_id = $1
		  AND c.status = 'ACTIVE'
		  AND c.starts_at <= $3
		  AND c.expires_at > $3
		  AND c.used_count < c.max_uses
		  AND (c.customer_id = $2 OR (c.customer_id IS NULL AND c.is_public = TRUE))
		  AND NOT EXISTS (
		      SELECT 1 FROM redemptions r
		      WHERE r.coupon_id = c.id AND r.customer_id = $2
		  )
		ORDER BY c.expires_at ASC
		LIMIT $4`, businessID, customerID, nowUTC, domainwallet.MaxBackFieldCoupons)
	if err != nil {
		return domainwallet.PassSnapshot{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cs           domainwallet.CouponSummary
			discountType string
			discountVal  int64
			currency     string
			rewardTitle  string
		)
		if err := rows.Scan(&cs.ID, &cs.Code, &cs.IsPersonal, &discountType, &discountVal, &currency, &rewardTitle, &cs.ExpiresAt); err != nil {
			return domainwallet.PassSnapshot{}, err
		}
		cs.BenefitLabel = formatCouponBenefit(discountType, discountVal, strings.TrimSpace(currency), rewardTitle)
		cs.ExpiresAt = cs.ExpiresAt.UTC()
		snap.ActiveCoupons = append(snap.ActiveCoupons, cs)
	}
	if err := rows.Err(); err != nil {
		return domainwallet.PassSnapshot{}, err
	}
	return domainwallet.NormalizeSnapshot(snap), nil
}

// GetBusinessClassSnapshot carga los datos de negocio, imágenes de marca y programa necesarios para LoyaltyClass (RF14/RF18/RF20/RF23).
func (r *WalletRepo) GetBusinessClassSnapshot(ctx context.Context, businessID string, now time.Time) (domainwallet.PassSnapshot, error) {
	const q = `
		SELECT b.id, b.name, b.latitude, b.longitude, COALESCE(b.address, ''),
		       COALESCE(b.relevant_text, ''), COALESCE(b.maps_url, ''), COALESCE(b.brand_color, ''),
		       COALESCE(b.logo_url, ''), COALESCE(b.hero_image_url, ''),
		       lp.stamps_goal, lp.reward_type, COALESCE(lp.reward_value, 0),
		       COALESCE(lp.reward_currency, ''), COALESCE(lp.reward_title, '')
		FROM businesses b
		LEFT JOIN loyalty_programs lp ON lp.business_id = b.id
		WHERE b.id = $1`

	var (
		snap           domainwallet.PassSnapshot
		lat, lng       *float64
		addr, relText  string
		mapsURL        string
		brandColorRaw  string
		stampsGoal     *int
		rewardType     *string
		rewardVal      int64
		rewardCurrency string
		rewardTitle    string
	)
	err := querier(ctx, r.pool).QueryRow(ctx, q, businessID).Scan(
		&snap.BusinessID, &snap.BusinessName, &lat, &lng, &addr, &relText, &mapsURL, &brandColorRaw,
		&snap.LogoURL, &snap.HeroImageURL,
		&stampsGoal, &rewardType, &rewardVal, &rewardCurrency, &rewardTitle,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domainwallet.PassSnapshot{}, business.ErrBusinessNotFound
	}
	if err != nil {
		return domainwallet.PassSnapshot{}, err
	}
	if stampsGoal == nil || rewardType == nil {
		return domainwallet.PassSnapshot{}, loyalty.ErrLoyaltyProgramNotConfigured
	}

	loc, err := business.NewLocationWithMapsURL(lat, lng, addr, relText, mapsURL)
	if err == nil {
		snap.Location = loc
	}
	color, err := vo.NewBrandColor(brandColorRaw)
	if err != nil {
		color = vo.DefaultBrandColor()
	}
	snap.BrandColor = color
	snap.StampsGoal = *stampsGoal
	snap.RewardSummary = formatCouponBenefit(*rewardType, rewardVal, strings.TrimSpace(rewardCurrency), rewardTitle)
	snap.UpdatedAt = now.UTC()
	return snap, nil
}

func (r *WalletRepo) queryPasses(ctx context.Context, q string, args ...any) ([]domainwallet.Pass, error) {
	rows, err := querier(ctx, r.pool).Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domainwallet.Pass
	for rows.Next() {
		p, err := scanWalletPass(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func scanWalletPass(row scanner) (*domainwallet.Pass, error) {
	var (
		p         domainwallet.Pass
		platform  string
		googleObj *string
	)
	err := row.Scan(
		&p.ID, &p.BusinessID, &p.CustomerID, &platform, &p.SerialNumber,
		&p.AuthTokenSalt, &googleObj, &p.LastEventMessage, &p.UpdatedAt, &p.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainwallet.ErrWalletPassNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Platform = domainwallet.Platform(platform)
	if googleObj != nil {
		p.GoogleObjectID = *googleObj
	}
	p.UpdatedAt = p.UpdatedAt.UTC()
	p.CreatedAt = p.CreatedAt.UTC()
	return &p, nil
}

func formatCouponBenefit(discountType string, value int64, currency, rewardTitle string) string {
	switch coupon.DiscountType(discountType) {
	case coupon.DiscountPercentage:
		return fmt.Sprintf("%d%% de descuento", value)
	case coupon.DiscountFixedAmount:
		whole := value / 100
		cents := value % 100
		if cents < 0 {
			cents = -cents
		}
		return fmt.Sprintf("$%d.%02d %s de descuento", whole, cents, currency)
	case coupon.DiscountFreeReward:
		if strings.TrimSpace(rewardTitle) != "" {
			return rewardTitle
		}
		return "Recompensa gratis"
	default:
		return "Beneficio especial"
	}
}
