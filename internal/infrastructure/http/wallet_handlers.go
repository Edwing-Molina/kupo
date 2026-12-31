package http

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	appbusiness "cupones-app/internal/application/business"
	appwallet "cupones-app/internal/application/wallet"
	domainauth "cupones-app/internal/domain/auth"
	domainbusiness "cupones-app/internal/domain/business"
	domainwallet "cupones-app/internal/domain/wallet"
)

const (
	maxPassKitLogBodyBytes   = 16 * 1024 // 16 KiB (RF17 / SEC-03)
	maxPassKitLogEntries     = 20
	maxPassKitLogEntrySize   = 512
	maxInternalJobBodySize   = 4 * 1024            // 4 KiB (RF19 / SEC-05)
	maxMapsResolveBodyBytes  = 4 * 1024            // 4 KiB (RF23 / ADR 0011 B1)
	maxAssetFileBytes        = 2 << 20             // 2 MiB exactos por imagen (RF20 / ADR 0009)
	maxAssetMultipartBodyLen = (2 << 20) + 64*1024 // 2 MiB + 64 KiB overhead multipart
)

// --- Perfil, Ubicación y Marca del Negocio (RF14) ---

func (h *apiHandler) handleGetBusinessProfile(w http.ResponseWriter, r *http.Request) {
	if h.businessProfileSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "business profile service is not configured"},
		})
		return
	}
	claims, _ := claimsFromContext(r.Context())
	b, err := h.businessProfileSvc.GetProfile(r.Context(), claims.BusinessID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, h.formatBusinessProfileResponse(b))
}

func (h *apiHandler) handleUpdateBusinessProfile(w http.ResponseWriter, r *http.Request) {
	if h.businessProfileSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "business profile service is not configured"},
		})
		return
	}
	claims, _ := claimsFromContext(r.Context())
	var req struct {
		Latitude     *float64 `json:"latitude"`
		Longitude    *float64 `json:"longitude"`
		Address      *string  `json:"address"`
		RelevantText *string  `json:"relevant_text"`
		MapsURL      *string  `json:"maps_url"`
		BrandColor   *string  `json:"brand_color"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	var addr, relText, mapsURL, color string
	if req.Address != nil {
		addr = *req.Address
	}
	if req.RelevantText != nil {
		relText = *req.RelevantText
	}
	if req.MapsURL != nil {
		mapsURL = *req.MapsURL
	}
	if req.BrandColor != nil {
		color = *req.BrandColor
	}

	b, err := h.businessProfileSvc.UpdateProfile(r.Context(), appbusiness.UpdateProfileInput{
		BusinessID:   claims.BusinessID,
		Latitude:     req.Latitude,
		Longitude:    req.Longitude,
		Address:      addr,
		RelevantText: relText,
		MapsURL:      mapsURL,
		BrandColor:   color,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, h.formatBusinessProfileResponse(b))
}

// handleResolveBusinessMapsURL resuelve enlaces de Google Maps con controles anti-SSRF (RF23 / RNF15).
func (h *apiHandler) handleResolveBusinessMapsURL(w http.ResponseWriter, r *http.Request) {
	if h.businessProfileSvc == nil {
		writeError(w, h.logger, appbusiness.ErrMapsResolverUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMapsResolveBodyBytes)
	var req struct {
		URL string `json:"url"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorEnvelope{
				Error: errorBody{Code: "PAYLOAD_TOO_LARGE", Message: "request body exceeds maximum allowed size"},
			})
			return
		}
		writeError(w, h.logger, errBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, h.logger, errBadRequest)
		return
	}

	resolved, err := h.businessProfileSvc.ResolveMapsURL(r.Context(), req.URL)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"latitude":          resolved.Coordinates.Latitude,
		"longitude":         resolved.Coordinates.Longitude,
		"maps_url":          resolved.MapsURL.String(),
		"suggested_address": resolved.SuggestedAddress,
	})
}

// handleUploadBusinessAsset recibe y optimiza logo/hero en memoria vía MultipartReader (cero /tmp, RF20).
func (h *apiHandler) handleUploadBusinessAsset(w http.ResponseWriter, r *http.Request) {
	if h.businessProfileSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "business profile service is not configured"},
		})
		return
	}
	if !h.businessProfileSvc.StorageEnabled() {
		writeError(w, h.logger, appbusiness.ErrStorageUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAssetMultipartBodyLen)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, h.logger, errBadRequest)
		return
	}

	var fileBytes []byte
	foundFile := false
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeError(w, h.logger, appbusiness.ErrImageTooLarge)
				return
			}
			writeError(w, h.logger, errBadRequest)
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		foundFile = true
		data, readErr := io.ReadAll(io.LimitReader(part, maxAssetFileBytes+1))
		_ = part.Close()
		if readErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(readErr, &maxErr) {
				writeError(w, h.logger, appbusiness.ErrImageTooLarge)
				return
			}
			writeError(w, h.logger, errBadRequest)
			return
		}
		if len(data) > maxAssetFileBytes {
			writeError(w, h.logger, appbusiness.ErrImageTooLarge)
			return
		}
		fileBytes = data
		break
	}
	if !foundFile || len(fileBytes) == 0 {
		writeError(w, h.logger, errBadRequest)
		return
	}

	claims, _ := claimsFromContext(r.Context())
	b, err := h.businessProfileSvc.UploadAsset(r.Context(), claims.BusinessID, r.PathValue("kind"), fileBytes)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, h.formatBusinessProfileResponse(b))
}

// handleDeleteBusinessAsset elimina el logo o hero del negocio en BD y best-effort en R2/S3 (RF20).
func (h *apiHandler) handleDeleteBusinessAsset(w http.ResponseWriter, r *http.Request) {
	if h.businessProfileSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "business profile service is not configured"},
		})
		return
	}
	claims, _ := claimsFromContext(r.Context())
	b, err := h.businessProfileSvc.DeleteAsset(r.Context(), claims.BusinessID, r.PathValue("kind"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, h.formatBusinessProfileResponse(b))
}

func (h *apiHandler) formatBusinessProfileResponse(b *domainbusiness.Business) map[string]any {
	var (
		lat, lng *float64
		addr     string
		relText  string
		mapsURL  string
	)
	if b.Location != nil {
		if b.Location.Coordinates != nil {
			la := b.Location.Coordinates.Latitude
			ln := b.Location.Coordinates.Longitude
			lat = &la
			lng = &ln
		}
		addr = b.Location.Address
		relText = b.Location.RelevantText
		mapsURL = b.Location.MapsURL.String()
	}
	var logoURL, heroURL *string
	if b.LogoURL != "" {
		v := b.LogoURL
		logoURL = &v
	}
	if b.HeroImageURL != "" {
		v := b.HeroImageURL
		heroURL = &v
	}
	storageEnabled := h.businessProfileSvc != nil && h.businessProfileSvc.StorageEnabled()
	return map[string]any{
		"business_id":     b.ID,
		"name":            b.Name,
		"currency":        b.Currency,
		"timezone":        b.Timezone,
		"latitude":        lat,
		"longitude":       lng,
		"address":         addr,
		"relevant_text":   relText,
		"maps_url":        mapsURL,
		"brand_color":     b.BrandColor.String(),
		"logo_url":        logoURL,
		"hero_image_url":  heroURL,
		"storage_enabled": storageEnabled,
	}
}

// --- Emisión Cliente Apple Wallet (.pkpass) y Google Wallet (Save JWT) (RF15, RF16) ---

func (h *apiHandler) handleIssueApplePass(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	claims, _ := claimsFromContext(r.Context())
	businessID, err := parseCanonicalUUID(r.PathValue("business_id"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	pkpass, serial, err := h.walletSvc.IssueApplePass(r.Context(), claims.UserID, businessID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.apple.pkpass")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pkpass"`, serial))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pkpass)
}

func (h *apiHandler) handleIssueGooglePass(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	claims, _ := claimsFromContext(r.Context())
	businessID, err := parseCanonicalUUID(r.PathValue("business_id"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	saveURL, err := h.walletSvc.IssueGooglePass(r.Context(), claims.UserID, businessID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"save_url": saveURL,
	})
}

// --- Apple PassKit Web Service v1 (5 endpoints, RF17) ---

func (h *apiHandler) handlePassKitRegister(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	authToken := extractApplePassAuthToken(r)
	if authToken == "" {
		writeError(w, h.logger, domainwallet.ErrWalletUnauthorized)
		return
	}

	var req struct {
		PushToken string `json:"pushToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	created, err := h.walletSvc.RegisterAppleDevice(
		r.Context(),
		r.PathValue("passTypeID"),
		r.PathValue("serial"),
		r.PathValue("deviceID"),
		req.PushToken,
		authToken,
	)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	if created {
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *apiHandler) handlePassKitListUpdated(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	var since *time.Time
	if rawSince := strings.TrimSpace(r.URL.Query().Get("passesUpdatedSince")); rawSince != "" {
		parsed, err := time.Parse(time.RFC3339Nano, rawSince)
		if err != nil {
			writeError(w, h.logger, errBadRequest)
			return
		}
		u := parsed.UTC().Truncate(time.Second)
		since = &u
	}

	serials, lastUpdated, err := h.walletSvc.ListUpdatedApplePasses(
		r.Context(),
		r.PathValue("deviceID"),
		r.PathValue("passTypeID"),
		since,
	)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	if len(serials) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"lastUpdated":   lastUpdated.UTC().Format(time.RFC3339),
		"serialNumbers": serials,
	})
}

func (h *apiHandler) handlePassKitGetPass(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	authToken := extractApplePassAuthToken(r)
	if authToken == "" {
		writeError(w, h.logger, domainwallet.ErrWalletUnauthorized)
		return
	}

	var ims *time.Time
	if rawIMS := strings.TrimSpace(r.Header.Get("If-Modified-Since")); rawIMS != "" {
		if parsed, err := http.ParseTime(rawIMS); err == nil {
			u := parsed.UTC()
			ims = &u
		}
	}

	pkpass, lastMod, notModified, err := h.walletSvc.GetLatestApplePass(
		r.Context(),
		r.PathValue("passTypeID"),
		r.PathValue("serial"),
		authToken,
		ims,
	)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	// Compatibilidad PassKit condicional (ADR 0007 [F2-04]).
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Del("Pragma")
	w.Header().Set("Last-Modified", lastMod.UTC().Format(http.TimeFormat))
	if notModified {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.apple.pkpass")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pkpass)
}

func (h *apiHandler) handlePassKitUnregister(w http.ResponseWriter, r *http.Request) {
	if h.walletSvc == nil {
		writeError(w, h.logger, appwallet.ErrWalletProviderUnavailable)
		return
	}
	authToken := extractApplePassAuthToken(r)
	if authToken == "" {
		writeError(w, h.logger, domainwallet.ErrWalletUnauthorized)
		return
	}
	if err := h.walletSvc.UnregisterAppleDevice(
		r.Context(),
		r.PathValue("passTypeID"),
		r.PathValue("serial"),
		r.PathValue("deviceID"),
		authToken,
	); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *apiHandler) handlePassKitLog(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPassKitLogBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorEnvelope{
				Error: errorBody{Code: "PAYLOAD_TOO_LARGE", Message: "log payload exceeds 16 KiB"},
			})
			return
		}
		writeError(w, h.logger, errBadRequest)
		return
	}
	var req struct {
		Logs []string `json:"logs"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, h.logger, errBadRequest)
		return
	}

	count := len(req.Logs)
	if count > maxPassKitLogEntries {
		count = maxPassKitLogEntries
	}
	if h.logger != nil {
		for i := range count {
			h.logger.Info("apple passkit client log",
				"source", "apple_passkit_client",
				"message", sanitizePassKitLogEntry(req.Logs[i]),
			)
		}
	}
	w.WriteHeader(http.StatusOK)
}

// --- Endpoint Interno de Alertas de Cupones por Vencer (RF19) ---

func (h *apiHandler) handleInternalExpiringCouponsJob(w http.ResponseWriter, r *http.Request) {
	// Rechazar peticiones provenientes de navegadores (RF19 / SEC-04).
	if strings.TrimSpace(r.Header.Get("Origin")) != "" || strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")) != "" {
		writeError(w, h.logger, domainauth.ErrForbidden)
		return
	}

	if h.internalJobSecret == "" || h.walletSvc == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Error: errorBody{Code: "UNAVAILABLE", Message: "internal expiry job is not configured"},
		})
		return
	}

	provided := r.Header.Get("X-Internal-Job-Secret")
	if !equalSecretConstantTime(provided, h.internalJobSecret) {
		writeError(w, h.logger, domainauth.ErrUnauthorized)
		return
	}

	batchSize := appwallet.DefaultExpiringBatchSize
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxInternalJobBodySize)
		var req struct {
			BatchSize int `json:"batch_size"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		err := dec.Decode(&req)
		if err != nil && !errors.Is(err, io.EOF) {
			writeError(w, h.logger, errBadRequest)
			return
		}
		if req.BatchSize > 0 {
			batchSize = req.BatchSize
		}
	}

	report, err := h.walletSvc.ProcessExpiringCoupons(r.Context(), batchSize)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"evaluated":         report.Evaluated,
		"notified":          report.Notified,
		"skipped_duplicate": report.SkippedDuplicate,
		"skipped_quota":     report.SkippedQuota,
		"failed":            report.Failed,
	})
}

func extractApplePassAuthToken(r *http.Request) string {
	const prefix = "ApplePass "
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(auth, prefix))
}

func sanitizePassKitLogEntry(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsControl(r) {
			continue
		}
		if b.Len()+len(string(r)) > maxPassKitLogEntrySize {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func equalSecretConstantTime(provided, expected string) bool {
	if provided == "" || expected == "" {
		return false
	}
	ha := sha256.Sum256([]byte(provided))
	hb := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}
