package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"cupones-app/internal/application"
	appauth "cupones-app/internal/application/auth"
	appbusiness "cupones-app/internal/application/business"
	appcustomer "cupones-app/internal/application/customer"
	appwallet "cupones-app/internal/application/wallet"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB (ADR 0003)

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var errBadRequest = errors.New("invalid request payload")

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errBadRequest
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errBadRequest
	}
	return nil
}

func writeError(w http.ResponseWriter, logger *slog.Logger, err error) {
	status, code, msg := mapError(err)
	if status == http.StatusInternalServerError && logger != nil {
		logger.Error("unhandled server error", "err", err)
	}
	writeJSON(w, status, errorEnvelope{
		Error: errorBody{
			Code:    code,
			Message: msg,
		},
	})
}

func mapError(err error) (status int, code, message string) {
	switch {
	case errors.Is(err, errBadRequest), errors.Is(err, application.ErrMissingIdempotencyKey):
		return http.StatusBadRequest, "BAD_REQUEST", err.Error()
	case errors.Is(err, appauth.ErrInvalidResetToken):
		return http.StatusBadRequest, "INVALID_RESET_TOKEN", "El enlace de recuperación es inválido o ha expirado"
	case errors.Is(err, appauth.ErrResetWeakPassword):
		return http.StatusBadRequest, "WEAK_PASSWORD", "La contraseña debe tener entre 8 y 128 caracteres"
	case errors.Is(err, domainauth.ErrUnauthorized), errors.Is(err, domainwallet.ErrWalletUnauthorized):
		return http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired credentials"
	case errors.Is(err, domainauth.ErrForbidden), errors.Is(err, domainauth.ErrStaffInactive),
		errors.Is(err, coupon.ErrCouponNotOwnedByCustomer):
		return http.StatusForbidden, "FORBIDDEN", "forbidden"
	case errors.Is(err, coupon.ErrCouponNotFound):
		return http.StatusNotFound, "COUPON_NOT_FOUND", "coupon not found"
	case errors.Is(err, customer.ErrCustomerNotFound):
		return http.StatusNotFound, "CUSTOMER_NOT_FOUND", "customer not found"
	case errors.Is(err, appauth.ErrStaffNotFound):
		return http.StatusNotFound, "STAFF_NOT_FOUND", "staff user not found"
	case errors.Is(err, business.ErrBusinessNotFound), errors.Is(err, appwallet.ErrCustomerNotEnrolledInBusiness),
		errors.Is(err, domainwallet.ErrWalletPassNotFound):
		return http.StatusNotFound, "NOT_FOUND", "resource not found"
	case errors.Is(err, loyalty.ErrLoyaltyProgramNotConfigured):
		return http.StatusNotFound, "LOYALTY_PROGRAM_NOT_CONFIGURED", "loyalty program is not configured"
	case errors.Is(err, domainwallet.ErrWalletDeviceLimitReached):
		return http.StatusConflict, "WALLET_DEVICE_LIMIT_REACHED", "maximum registered devices per pass reached"
	case errors.Is(err, appwallet.ErrWalletProviderUnavailable):
		return http.StatusServiceUnavailable, "WALLET_PROVIDER_UNAVAILABLE", "wallet provider is not configured"
	case errors.Is(err, appbusiness.ErrStorageUnavailable):
		return http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "object storage is not configured"
	case errors.Is(err, appbusiness.ErrMapsResolverUnavailable):
		return http.StatusServiceUnavailable, "MAPS_RESOLVER_UNAVAILABLE", "google maps resolver is not configured"
	case errors.Is(err, appbusiness.ErrMapsResolverUpstream):
		return http.StatusBadGateway, "MAPS_RESOLVER_UPSTREAM_ERROR", "could not reach google maps to resolve url"
	case errors.Is(err, appbusiness.ErrImageTooLarge):
		return http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", err.Error()
	case errors.Is(err, coupon.ErrCouponCodeAlreadyExists):
		return http.StatusConflict, "COUPON_CODE_ALREADY_EXISTS", "coupon code already exists"
	case errors.Is(err, appauth.ErrEmailAlreadyExists):
		return http.StatusConflict, "EMAIL_ALREADY_EXISTS", "email already exists"
	case errors.Is(err, customer.ErrPhoneAlreadyExists):
		return http.StatusConflict, "PHONE_ALREADY_EXISTS", "phone or email already exists"
	case errors.Is(err, coupon.ErrCouponExhausted):
		return http.StatusConflict, "COUPON_EXHAUSTED", "coupon has reached its maximum uses"
	case errors.Is(err, coupon.ErrCouponAlreadyRedeemedByUser):
		return http.StatusConflict, "COUPON_ALREADY_REDEEMED", "customer has already redeemed this coupon"
	case errors.Is(err, loyalty.ErrStampDailyLimitReached):
		return http.StatusConflict, "STAMP_DAILY_LIMIT_REACHED", "daily stamp limit reached"
	case errors.Is(err, application.ErrIdempotencyConflict):
		return http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key reused with different payload"
	case errors.Is(err, coupon.ErrCouponExpired):
		return http.StatusUnprocessableEntity, "COUPON_EXPIRED", "coupon has expired"
	case errors.Is(err, coupon.ErrCouponNotStarted):
		return http.StatusUnprocessableEntity, "COUPON_NOT_STARTED", "coupon is not active yet"
	case errors.Is(err, coupon.ErrCouponRevoked):
		return http.StatusUnprocessableEntity, "COUPON_REVOKED", "coupon has been revoked"
	case errors.Is(err, coupon.ErrCurrencyMismatch):
		return http.StatusUnprocessableEntity, "CURRENCY_MISMATCH", "order currency does not match coupon currency"
	case errors.Is(err, coupon.ErrMinOrderNotMet):
		return http.StatusUnprocessableEntity, "MIN_ORDER_NOT_MET", "minimum order amount not met"
	case errors.Is(err, vo.ErrInvalidMapsURL):
		return http.StatusUnprocessableEntity, "INVALID_MAPS_URL", "invalid google maps url"
	case errors.Is(err, appbusiness.ErrMapsURLUnresolvable):
		return http.StatusUnprocessableEntity, "MAPS_URL_UNRESOLVABLE", "could not extract coordinates from google maps url"
	case isValidationError(err):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error()
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"
	}
}

func isValidationError(err error) bool {
	return errors.Is(err, vo.ErrInvalidCurrency) ||
		errors.Is(err, vo.ErrNegativeMoney) ||
		errors.Is(err, vo.ErrInvalidPhone) ||
		errors.Is(err, vo.ErrInvalidCoordinates) ||
		errors.Is(err, vo.ErrInvalidBrandColor) ||
		errors.Is(err, business.ErrInvalidBusinessID) ||
		errors.Is(err, business.ErrInvalidBusinessName) ||
		errors.Is(err, business.ErrInvalidTimezone) ||
		errors.Is(err, business.ErrInvalidAddress) ||
		errors.Is(err, business.ErrInvalidRelevantText) ||
		errors.Is(err, business.ErrInvalidAssetKind) ||
		errors.Is(err, appbusiness.ErrInvalidImage) ||
		errors.Is(err, appbusiness.ErrImageDimensionsExceeded) ||
		errors.Is(err, domainauth.ErrInvalidRole) ||
		errors.Is(err, domainauth.ErrInvalidEmail) ||
		errors.Is(err, domainauth.ErrInvalidStaffData) ||
		errors.Is(err, appauth.ErrWeakPassword) ||
		errors.Is(err, appcustomer.ErrWeakPassword) ||
		errors.Is(err, customer.ErrInvalidCustomerData) ||
		errors.Is(err, customer.ErrInvalidQRToken) ||
		errors.Is(err, customer.ErrInvalidEmail) ||
		errors.Is(err, loyalty.ErrInvalidStampsGoal) ||
		errors.Is(err, loyalty.ErrInvalidRewardConfig) ||
		errors.Is(err, loyalty.ErrInvalidStampExpiration) ||
		errors.Is(err, loyalty.ErrInvalidDailyLimit) ||
		errors.Is(err, coupon.ErrInvalidCouponCode) ||
		errors.Is(err, coupon.ErrInvalidDiscount) ||
		errors.Is(err, coupon.ErrInvalidDateRange) ||
		errors.Is(err, coupon.ErrInvalidMaxUses) ||
		errors.Is(err, coupon.ErrInvalidOrderAmount) ||
		errors.Is(err, domainwallet.ErrInvalidWalletPlatform) ||
		errors.Is(err, domainwallet.ErrInvalidDeviceID) ||
		errors.Is(err, domainwallet.ErrInvalidPushToken)
}
