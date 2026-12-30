package http

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	appauth "cupones-app/internal/application/auth"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	domainauth "cupones-app/internal/domain/auth"
	domaincoupon "cupones-app/internal/domain/coupon"
	domainloyalty "cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
	"cupones-app/internal/infrastructure/security"

	"github.com/google/uuid"
)

func parseCanonicalUUID(raw string) (string, error) {
	u, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errBadRequest
	}
	return u.String(), nil
}

func (h *apiHandler) setSessionCookies(w http.ResponseWriter, tokens appauth.SessionTokens) {
	http.SetCookie(w, &http.Cookie{
		Name:     accessCookieName,
		Value:    tokens.AccessToken,
		Path:     "/api/v1",
		MaxAge:   int(security.AccessTokenTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    tokens.RefreshToken,
		Path:     "/api/v1/auth",
		MaxAge:   int(security.RefreshTokenTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *apiHandler) clearSessionCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     accessCookieName,
		Value:    "",
		Path:     "/api/v1",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/v1/auth",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *apiHandler) handleRegisterBusiness(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BusinessName string `json:"business_name"`
		Currency     string `json:"currency"`
		Timezone     string `json:"timezone"`
		AdminName    string `json:"admin_name"`
		AdminEmail   string `json:"admin_email"`
		Password     string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	out, err := h.authSvc.RegisterBusiness(r.Context(), appauth.RegisterBusinessInput{
		BusinessName: req.BusinessName,
		Currency:     req.Currency,
		Timezone:     req.Timezone,
		AdminName:    req.AdminName,
		AdminEmail:   req.AdminEmail,
		Password:     req.Password,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"business": map[string]any{
			"id":       out.Business.ID,
			"name":     out.Business.Name,
			"currency": out.Business.Currency,
			"timezone": out.Business.Timezone,
		},
		"admin": map[string]any{
			"id":    out.Admin.ID,
			"name":  out.Admin.Name,
			"email": out.Admin.Email,
			"role":  out.Admin.Role,
		},
	})
}

func (h *apiHandler) handleRegisterCustomerSelf(w http.ResponseWriter, r *http.Request) {
	h.registerCustomer(w, r, "")
}

func (h *apiHandler) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	if h.passwordResetSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "password reset is not configured"},
		})
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	if err := h.passwordResetSvc.RequestReset(r.Context(), req.Email); err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Si el correo está registrado, recibirás un enlace para restablecer tu contraseña.",
	})
}

func (h *apiHandler) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if h.passwordResetSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "password reset is not configured"},
		})
		return
	}
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	if err := h.passwordResetSvc.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Tu contraseña ha sido actualizada correctamente.",
	})
}

func (h *apiHandler) handleRegisterCustomerReception(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	h.registerCustomer(w, r, claims.BusinessID)
}

func (h *apiHandler) registerCustomer(w http.ResponseWriter, r *http.Request, businessID string) {
	var req struct {
		Name     string `json:"name"`
		Phone    string `json:"phone"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	c, err := h.customerSvc.Register(r.Context(), appcustomer.RegisterInput{
		Name:       req.Name,
		Phone:      req.Phone,
		Email:      req.Email,
		Password:   req.Password,
		BusinessID: businessID,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       c.ID,
		"name":     c.Name,
		"phone":    c.Phone,
		"email":    c.Email,
		"qr_token": c.QRToken,
	})
}

func (h *apiHandler) handleLoginStaff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	tokens, err := h.sessionSvc.LoginStaff(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	h.setSessionCookies(w, tokens)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":     tokens.Claims.UserID,
		"role":        tokens.Claims.Role,
		"business_id": tokens.Claims.BusinessID,
	})
}

func (h *apiHandler) handleLoginCustomer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	tokens, err := h.sessionSvc.LoginCustomer(r.Context(), req.Identifier, req.Password)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	h.setSessionCookies(w, tokens)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": tokens.Claims.UserID,
		"role":    tokens.Claims.Role,
	})
}

func (h *apiHandler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil {
		writeError(w, h.logger, errBadRequest)
		return
	}
	tokens, err := h.sessionSvc.Refresh(r.Context(), cookie.Value)
	if err != nil {
		h.clearSessionCookies(w)
		writeError(w, h.logger, err)
		return
	}
	h.setSessionCookies(w, tokens)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":     tokens.Claims.UserID,
		"role":        tokens.Claims.Role,
		"business_id": tokens.Claims.BusinessID,
	})
}

func (h *apiHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(refreshCookieName); err == nil {
		_ = h.sessionSvc.Logout(r.Context(), cookie.Value)
	}
	h.clearSessionCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (h *apiHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	if claims.Role == domainauth.RoleAdmin || claims.Role == domainauth.RoleReception {
		status, err := h.staffStatus.GetStatusByID(r.Context(), claims.UserID)
		if err != nil || status != domainauth.StaffStatusActive {
			writeError(w, h.logger, domainauth.ErrStaffInactive)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":     claims.UserID,
		"role":        claims.Role,
		"business_id": claims.BusinessID,
	})
}

func (h *apiHandler) handleCreateReception(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	u, err := h.authSvc.CreateReception(r.Context(), appauth.CreateReceptionInput{
		BusinessID: claims.BusinessID,
		Name:       req.Name,
		Email:      req.Email,
		Password:   req.Password,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":     u.ID,
		"name":   u.Name,
		"email":  u.Email,
		"role":   u.Role,
		"status": u.Status,
	})
}

func (h *apiHandler) handleListStaff(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	list, err := h.authSvc.ListReception(r.Context(), claims.BusinessID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, u := range list {
		items = append(items, map[string]any{
			"id":         u.ID,
			"name":       u.Name,
			"email":      u.Email,
			"role":       u.Role,
			"status":     u.Status,
			"created_at": u.CreatedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleSetReceptionStatus(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	staffID, err := parseCanonicalUUID(r.PathValue("id"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	u, err := h.authSvc.SetReceptionStatus(r.Context(), claims.BusinessID, staffID, req.Active)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":     u.ID,
		"status": u.Status,
	})
}

func (h *apiHandler) handleConfigureLoyalty(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		StampsGoal      int    `json:"stamps_goal"`
		RewardType      string `json:"reward_type"`
		RewardValue     int64  `json:"reward_value"`
		RewardCurrency  string `json:"reward_currency"`
		RewardTitle     string `json:"reward_title"`
		RewardValidDays int    `json:"reward_valid_days"`
		StampExpValue   *int   `json:"stamp_exp_value"`
		StampExpUnit    string `json:"stamp_exp_unit"`
		MaxStampsPerDay *int   `json:"max_stamps_per_day"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	var exp *domainloyalty.StampExpiration
	if req.StampExpValue != nil || strings.TrimSpace(req.StampExpUnit) != "" {
		val := 0
		if req.StampExpValue != nil {
			val = *req.StampExpValue
		}
		e, err := domainloyalty.NewStampExpiration(val, domainloyalty.ExpirationUnit(strings.ToUpper(strings.TrimSpace(req.StampExpUnit))))
		if err != nil {
			writeError(w, h.logger, err)
			return
		}
		exp = &e
	}

	prog, err := h.loyaltySvc.ConfigureProgram(r.Context(), domainloyalty.ProgramParams{
		BusinessID:      claims.BusinessID,
		StampsGoal:      req.StampsGoal,
		RewardType:      domainloyalty.RewardType(strings.ToUpper(strings.TrimSpace(req.RewardType))),
		RewardValue:     req.RewardValue,
		RewardCurrency:  vo.Currency(req.RewardCurrency),
		RewardTitle:     req.RewardTitle,
		RewardValidDays: req.RewardValidDays,
		StampExpiration: exp,
		MaxStampsPerDay: req.MaxStampsPerDay,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"business_id":        prog.BusinessID,
		"stamps_goal":        prog.StampsGoal,
		"reward_type":        prog.RewardType,
		"reward_value":       prog.RewardValue,
		"reward_currency":    prog.RewardCurrency,
		"reward_title":       prog.RewardTitle,
		"reward_valid_days":  prog.RewardValidDays,
		"max_stamps_per_day": prog.MaxStampsPerDay,
		"updated_at":         prog.UpdatedAt.Format(time.RFC3339),
	})
}

// handleLookupCustomer recibe qr o phone en cuerpo JSON (evitando PII en URLs) y no expone qr_token ni email.
func (h *apiHandler) handleLookupCustomer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QR    string `json:"qr"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	qr := strings.TrimSpace(req.QR)
	if qr != "" {
		canonicalQR, err := parseCanonicalUUID(qr)
		if err != nil {
			writeError(w, h.logger, err)
			return
		}
		qr = canonicalQR
	}

	c, err := h.customerSvc.Lookup(r.Context(), qr, req.Phone)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":    c.ID,
		"name":  c.Name,
		"phone": c.Phone,
	})
}

func (h *apiHandler) handleGrantStamp(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		CustomerID     string `json:"customer_id"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	customerID, err := parseCanonicalUUID(req.CustomerID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}

	out, err := h.loyaltySvc.GrantStamp(r.Context(), apployalty.GrantStampInput{
		BusinessID:     claims.BusinessID,
		CustomerID:     customerID,
		StaffID:        claims.UserID,
		IdempotencyKey: key,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp := map[string]any{
		"stamp_id":      out.Stamp.ID,
		"active_stamps": out.ActiveStamps,
		"stamps_goal":   out.StampsGoal,
		"created_at":    out.Stamp.CreatedAt.Format(time.RFC3339),
	}
	if out.Stamp.ExpiresAt != nil {
		resp["expires_at"] = out.Stamp.ExpiresAt.Format(time.RFC3339)
	}
	if out.RewardCoupon != nil {
		resp["reward_coupon"] = map[string]any{
			"id":            out.RewardCoupon.ID,
			"code":          out.RewardCoupon.Code,
			"discount_type": out.RewardCoupon.DiscountType,
			"reward_title":  out.RewardCoupon.RewardTitle,
			"expires_at":    out.RewardCoupon.ExpiresAt.Format(time.RFC3339),
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *apiHandler) handleCreateCoupon(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		Code              string `json:"code"`
		IsPublic          bool   `json:"is_public"`
		DiscountType      string `json:"discount_type"`
		DiscountValue     int64  `json:"discount_value"`
		Currency          string `json:"currency"`
		RewardTitle       string `json:"reward_title"`
		MinOrderAmount    int64  `json:"min_order_amount"`
		MaxDiscountAmount *int64 `json:"max_discount_amount"`
		MaxUses           int    `json:"max_uses"`
		StartsAt          string `json:"starts_at"`
		ExpiresAt         string `json:"expires_at"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	startsAt, err := time.Parse(time.RFC3339, req.StartsAt)
	if err != nil {
		writeError(w, h.logger, errBadRequest)
		return
	}
	expiresAt, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil {
		writeError(w, h.logger, errBadRequest)
		return
	}

	c, err := h.couponSvc.Create(r.Context(), appcoupon.CreateInput{
		BusinessID:        claims.BusinessID,
		Code:              req.Code,
		IsPublic:          req.IsPublic,
		DiscountType:      domaincoupon.DiscountType(strings.ToUpper(strings.TrimSpace(req.DiscountType))),
		DiscountValue:     req.DiscountValue,
		Currency:          vo.Currency(req.Currency),
		RewardTitle:       req.RewardTitle,
		MinOrderAmount:    req.MinOrderAmount,
		MaxDiscountAmount: req.MaxDiscountAmount,
		MaxUses:           req.MaxUses,
		StartsAt:          startsAt.UTC(),
		ExpiresAt:         expiresAt.UTC(),
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":            c.ID,
		"code":          c.Code,
		"is_public":     c.IsPublic,
		"discount_type": c.DiscountType,
		"status":        c.Status,
		"max_uses":      c.MaxUses,
		"starts_at":     c.StartsAt.Format(time.RFC3339),
		"expires_at":    c.ExpiresAt.Format(time.RFC3339),
	})
}

func (h *apiHandler) handleListCoupons(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	list, err := h.couponSvc.List(r.Context(), claims.BusinessID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, c := range list {
		items = append(items, map[string]any{
			"id":                  c.ID,
			"code":                c.Code,
			"is_public":           c.IsPublic,
			"is_personal":         c.CustomerID != "",
			"discount_type":       c.DiscountType,
			"discount_value":      c.DiscountValue,
			"currency":            c.Currency,
			"reward_title":        c.RewardTitle,
			"min_order_amount":    c.MinOrderAmount,
			"max_discount_amount": c.MaxDiscountAmount,
			"max_uses":            c.MaxUses,
			"used_count":          c.UsedCount,
			"status":              c.Status,
			"starts_at":           c.StartsAt.Format(time.RFC3339),
			"expires_at":          c.ExpiresAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleValidateCoupon(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		CouponID    string `json:"coupon_id"`
		Code        string `json:"code"`
		CustomerID  string `json:"customer_id"`
		OrderAmount int64  `json:"order_amount"`
		Currency    string `json:"currency"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	customerID, err := parseCanonicalUUID(req.CustomerID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	couponID := strings.TrimSpace(req.CouponID)
	if couponID != "" {
		couponID, err = parseCanonicalUUID(couponID)
		if err != nil {
			writeError(w, h.logger, err)
			return
		}
	}

	eval, err := h.couponSvc.Validate(r.Context(), appcoupon.ValidateInput{
		BusinessID:  claims.BusinessID,
		CouponID:    couponID,
		Code:        req.Code,
		CustomerID:  customerID,
		OrderAmount: req.OrderAmount,
		Currency:    vo.Currency(strings.ToUpper(strings.TrimSpace(req.Currency))),
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"order_amount":    eval.OrderAmount,
		"discount_amount": eval.DiscountAmount,
		"final_amount":    eval.FinalAmount,
		"currency":        eval.Currency,
		"reward_title":    eval.RewardTitle,
	})
}

func (h *apiHandler) handleRedeemCoupon(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		CouponID       string `json:"coupon_id"`
		Code           string `json:"code"`
		CustomerID     string `json:"customer_id"`
		OrderAmount    int64  `json:"order_amount"`
		Currency       string `json:"currency"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	customerID, err := parseCanonicalUUID(req.CustomerID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	couponID := strings.TrimSpace(req.CouponID)
	if couponID != "" {
		couponID, err = parseCanonicalUUID(couponID)
		if err != nil {
			writeError(w, h.logger, err)
			return
		}
	}

	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = req.IdempotencyKey
	}

	rec, err := h.couponSvc.Redeem(r.Context(), appcoupon.RedeemInput{
		BusinessID:     claims.BusinessID,
		CouponID:       couponID,
		Code:           req.Code,
		CustomerID:     customerID,
		StaffID:        claims.UserID,
		IdempotencyKey: key,
		OrderAmount:    req.OrderAmount,
		Currency:       vo.Currency(strings.ToUpper(strings.TrimSpace(req.Currency))),
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"redemption_id":   rec.ID,
		"coupon_id":       rec.CouponID,
		"customer_id":     rec.CustomerID,
		"order_amount":    rec.OrderAmount,
		"discount_amount": rec.DiscountAmount,
		"final_amount":    rec.FinalAmount,
		"currency":        rec.Currency,
		"redeemed_at":     rec.RedeemedAt.Format(time.RFC3339),
	})
}

func (h *apiHandler) handleRevokeCoupon(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	code := r.PathValue("code")
	c, err := h.couponSvc.Revoke(r.Context(), claims.BusinessID, "", code)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":     c.ID,
		"code":   c.Code,
		"status": c.Status,
	})
}

func (h *apiHandler) handleCustomerPortal(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	portal, err := h.portalReader.GetCustomerPortal(r.Context(), claims.UserID, h.clk.Now().UTC())
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	var appleEnabled, googleEnabled bool
	if h.walletSvc != nil {
		st := h.walletSvc.ProviderStatus()
		appleEnabled = st.AppleEnabled
		googleEnabled = st.GoogleEnabled
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"CustomerID":            portal.CustomerID,
		"Name":                  portal.Name,
		"Phone":                 portal.Phone,
		"QRToken":               portal.QRToken,
		"StampCards":            portal.StampCards,
		"Coupons":               portal.Coupons,
		"Redemptions":           portal.Redemptions,
		"apple_wallet_enabled":  appleEnabled,
		"google_wallet_enabled": googleEnabled,
	})
}

func (h *apiHandler) handleBusinessSummary(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFromContext(r.Context())
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	code := r.URL.Query().Get("code")

	summary, err := h.summaryReader.GetBusinessSummary(r.Context(), claims.BusinessID, limit, offset, code)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics": map[string]any{
			"total_stamps_granted": summary.TotalStampsGranted,
			"total_coupons":        summary.TotalCoupons,
			"active_coupons":       summary.ActiveCoupons,
			"total_redemptions":    summary.TotalRedemptions,
		},
		"items": summary.Redemptions,
		"pagination": map[string]int{
			"limit":  summary.Limit,
			"offset": summary.Offset,
			"total":  summary.Total,
		},
	})
}
