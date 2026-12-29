// Package wallet orquesta la emisión de pases Apple/Google Wallet, el protocolo PassKit,
// las actualizaciones push ante eventos de negocio y el job de cupones próximos a vencer (RF15-RF19).
package wallet

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"cupones-app/internal/domain/clock"
	domainwallet "cupones-app/internal/domain/wallet"
)

const (
	// DefaultExpiringBatchSize es el tamaño por defecto de lote en RF19.
	DefaultExpiringBatchSize = 100
	// MaxExpiringBatchSize es el tamaño máximo permitido por invocación en RF19.
	MaxExpiringBatchSize = 500
	// MaxFanOutPassesPerBusiness acota las actualizaciones por evento de negocio para proteger Cloud Run.
	MaxFanOutPassesPerBusiness = 500

	expiringJobBudget      = 10 * time.Second
	expiringCallTimeout    = 4 * time.Second
	expiringWorkerPoolSize = 5
	defaultExpiryWindow    = 24 * time.Hour
)

var (
	// ErrWalletProviderUnavailable indica que el proveedor solicitado (Apple/Google) no está configurado.
	ErrWalletProviderUnavailable = errors.New("wallet provider is not configured")
	// ErrCustomerNotEnrolledInBusiness indica que el cliente no pertenece al negocio (404 uniforme).
	ErrCustomerNotEnrolledInBusiness = errors.New("customer not enrolled in business")
	// ErrWalletPushQuotaExceeded indica que el pase Google alcanzó su cuota de 3 push/24h.
	ErrWalletPushQuotaExceeded = errors.New("google wallet push quota exceeded")
	// ErrAPNsTokenUnregistered indica que APNs respondió 410 Unregistered y el dispositivo debe depurarse.
	ErrAPNsTokenUnregistered = errors.New("apns device push token unregistered")
)

// ClaimOutcome representa el resultado atómico de reclamar una alerta de vencimiento en BD (ADR 0008).
type ClaimOutcome string

// Posibles resultados de ClaimExpiryNotification.
const (
	ClaimClaimed       ClaimOutcome = "CLAIMED"
	ClaimDuplicate     ClaimOutcome = "DUPLICATE"
	ClaimQuotaExceeded ClaimOutcome = "QUOTA_EXCEEDED"
)

// ClaimResult contiene el outcome y el ID de notificación si fue reclamada.
type ClaimResult struct {
	Outcome        ClaimOutcome
	NotificationID string
}

// ExpiringCandidate representa un par (pase activo, cupón próximo a vencer) candidato en RF19.
type ExpiringCandidate struct {
	Pass         domainwallet.Pass
	CouponID     string
	CouponCode   string
	BenefitLabel string
	BusinessName string
	ExpiresAt    time.Time
}

// PassStore gestiona persistencia base de pases Wallet (puerto pequeño del consumidor).
type PassStore interface {
	UpsertPass(ctx context.Context, p *domainwallet.Pass) (*domainwallet.Pass, error)
	GetBySerial(ctx context.Context, serial string) (*domainwallet.Pass, error)
	TouchPass(ctx context.Context, passID, eventMsg string, now time.Time) error
	ListActivePassesByCustomer(ctx context.Context, businessID, customerID string) ([]domainwallet.Pass, error)
	ListActivePassesByBusiness(ctx context.Context, businessID string, limit int) ([]domainwallet.Pass, error)
}

// AppleRegistrationStore gestiona dispositivos iOS registrados vía Apple PassKit Web Service.
type AppleRegistrationStore interface {
	RegisterAppleDevice(ctx context.Context, passID, deviceID, pushToken string, maxDevices int, now time.Time) (created bool, err error)
	UnregisterAppleDevice(ctx context.Context, passID, deviceID string) error
	DeleteAppleDeviceByPushToken(ctx context.Context, passID, pushToken string) error
	ListApplePushTokens(ctx context.Context, passID string) ([]string, error)
	ListUpdatedSerialsForDevice(ctx context.Context, deviceID string, since *time.Time) ([]string, time.Time, error)
}

// GoogleQuotaStore gestiona la reserva atómica de cuota 3 push / 24h para eventos en vivo (RF18).
type GoogleQuotaStore interface {
	ReserveGooglePushQuota(ctx context.Context, passID, reason string, maxPer24h int, now time.Time) (allowed bool, err error)
}

// ExpiryNotificationStore gestiona candidatos y reclamo atómico de alertas de vencimiento (RF19).
type ExpiryNotificationStore interface {
	ListExpiringCandidates(ctx context.Context, now time.Time, window time.Duration, batchSize int) ([]ExpiringCandidate, error)
	ClaimExpiryNotification(ctx context.Context, passID, couponID string, reserveGoogleQuota bool, maxPer24h int, now time.Time) (ClaimResult, error)
	MarkExpiryNotificationStatus(ctx context.Context, notifID string, status domainwallet.NotificationStatus, now time.Time) error
}

// SnapshotReader construye snapshots proyectados del pase a partir del estado transaccional.
type SnapshotReader interface {
	GetPassSnapshot(ctx context.Context, businessID, customerID string, now time.Time) (domainwallet.PassSnapshot, error)
	GetBusinessClassSnapshot(ctx context.Context, businessID string, now time.Time) (domainwallet.PassSnapshot, error)
}

// ApplePassPackager construye y firma paquetes .pkpass (RFC 5652 CMS + ZIP).
type ApplePassPackager interface {
	PassTypeID() string
	BuildPKPass(snapshot domainwallet.PassSnapshot, serialNumber, authToken string) ([]byte, error)
}

// AppleTokenDeriver deriva y verifica deterministamente authenticationToken sin almacenar secretos en BD.
type AppleTokenDeriver interface {
	DeriveToken(serialNumber string, salt []byte) string
	VerifyToken(provided, serialNumber string, salt []byte) bool
}

// APNsClient envía notificaciones push vacías a dispositivos Apple Wallet vía HTTP/2.
type APNsClient interface {
	SendPassUpdate(ctx context.Context, pushToken string) error
}

// GoogleWalletClient sincroniza clases/objetos, envía mensajes push y firma skinny Save JWT.
type GoogleWalletClient interface {
	IssuerID() string
	SyncLoyaltyClass(ctx context.Context, classID string, snapshot domainwallet.PassSnapshot) error
	SyncLoyaltyObject(ctx context.Context, classID, objectID string, snapshot domainwallet.PassSnapshot) error
	AddMessage(ctx context.Context, objectID, header, body string) error
	SignSaveURL(objectID string) (string, error)
}

// AsyncDispatcher ejecuta tareas de actualización push sin bloquear transacciones ACID.
type AsyncDispatcher interface {
	Enqueue(name string, fn func(ctx context.Context)) bool
}

// ProviderStatus indica qué proveedores de billetera están habilitados en este entorno.
type ProviderStatus struct {
	AppleEnabled  bool
	GoogleEnabled bool
}

// ExpiringJobReport resume los contadores agregados de RF19 (cero PII, sin tags de transporte en application).
type ExpiringJobReport struct {
	Evaluated        int
	Notified         int
	SkippedDuplicate int
	SkippedQuota     int
	Failed           int
}

// Config agrupa los parámetros de configuración de negocio para wallet.Service.
type Config struct {
	Env               string
	ExpiryAlertWindow time.Duration
}

// ServiceDeps agrupa todas las dependencias inyectadas al servicio de Wallet.
type ServiceDeps struct {
	Passes        PassStore
	AppleRegs     AppleRegistrationStore
	GoogleQuota   GoogleQuotaStore
	ExpiryNotifs  ExpiryNotificationStore
	Snapshots     SnapshotReader
	ApplePackager ApplePassPackager
	AppleDeriver  AppleTokenDeriver
	APNs          APNsClient
	GoogleClient  GoogleWalletClient
	Dispatcher    AsyncDispatcher
	Clock         clock.Clock
	IDs           clock.IDGenerator
	Logger        *slog.Logger
	Config        Config
}

// Service orquesta todos los casos de uso de Apple Wallet y Google Wallet (RF15-RF19).
type Service struct {
	passes        PassStore
	appleRegs     AppleRegistrationStore
	googleQuota   GoogleQuotaStore
	expiryNotifs  ExpiryNotificationStore
	snapshots     SnapshotReader
	applePackager ApplePassPackager
	appleDeriver  AppleTokenDeriver
	apns          APNsClient
	googleClient  GoogleWalletClient
	dispatcher    AsyncDispatcher
	clk           clock.Clock
	ids           clock.IDGenerator
	logger        *slog.Logger
	env           string
	expiryWindow  time.Duration
}

// NewService construye el servicio de aplicación Wallet.
func NewService(d ServiceDeps) *Service {
	win := d.Config.ExpiryAlertWindow
	if win <= 0 {
		win = defaultExpiryWindow
	}
	return &Service{
		passes:        d.Passes,
		appleRegs:     d.AppleRegs,
		googleQuota:   d.GoogleQuota,
		expiryNotifs:  d.ExpiryNotifs,
		snapshots:     d.Snapshots,
		applePackager: d.ApplePackager,
		appleDeriver:  d.AppleDeriver,
		apns:          d.APNs,
		googleClient:  d.GoogleClient,
		dispatcher:    d.Dispatcher,
		clk:           d.Clock,
		ids:           d.IDs,
		logger:        d.Logger,
		env:           d.Config.Env,
		expiryWindow:  win,
	}
}

// ProviderStatus informa qué billeteras nativas están activas en el servidor.
func (s *Service) ProviderStatus() ProviderStatus {
	return ProviderStatus{
		AppleEnabled:  s.applePackager != nil && s.appleDeriver != nil,
		GoogleEnabled: s.googleClient != nil,
	}
}

// IssueApplePass genera o reutiliza el pase Apple Wallet del cliente y devuelve el .pkpass firmado (RF15).
func (s *Service) IssueApplePass(ctx context.Context, customerID, businessID string) ([]byte, string, error) {
	if !s.ProviderStatus().AppleEnabled {
		return nil, "", ErrWalletProviderUnavailable
	}

	now := s.clk.Now().UTC()
	snap, err := s.snapshots.GetPassSnapshot(ctx, businessID, customerID, now)
	if err != nil {
		return nil, "", err
	}

	passID, err := s.ids.NewID()
	if err != nil {
		return nil, "", fmt.Errorf("generate apple pass id: %w", err)
	}
	serial, err := s.ids.NewID()
	if err != nil {
		return nil, "", fmt.Errorf("generate apple serial: %w", err)
	}
	salt := make([]byte, domainwallet.MinAuthTokenSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return nil, "", fmt.Errorf("generate auth salt: %w", err)
	}

	candidate, err := domainwallet.NewApplePass(passID, businessID, customerID, serial, salt, now)
	if err != nil {
		return nil, "", err
	}
	persisted, err := s.passes.UpsertPass(ctx, candidate)
	if err != nil {
		return nil, "", fmt.Errorf("upsert apple pass: %w", err)
	}

	snap.LastEventMessage = persisted.LastEventMessage
	snap.UpdatedAt = persisted.UpdatedAt
	snap = domainwallet.NormalizeSnapshot(snap)

	authToken := s.appleDeriver.DeriveToken(persisted.SerialNumber, persisted.AuthTokenSalt)
	pkpass, err := s.applePackager.BuildPKPass(snap, persisted.SerialNumber, authToken)
	if err != nil {
		return nil, "", fmt.Errorf("build pkpass: %w", err)
	}
	return pkpass, persisted.SerialNumber, nil
}

// IssueGooglePass sincroniza LoyaltyClass/LoyaltyObject y devuelve el skinny Save URL RS256 (RF16).
func (s *Service) IssueGooglePass(ctx context.Context, customerID, businessID string) (string, error) {
	if !s.ProviderStatus().GoogleEnabled {
		return "", ErrWalletProviderUnavailable
	}

	now := s.clk.Now().UTC()
	snap, err := s.snapshots.GetPassSnapshot(ctx, businessID, customerID, now)
	if err != nil {
		return "", err
	}

	passID, err := s.ids.NewID()
	if err != nil {
		return "", fmt.Errorf("generate google pass id: %w", err)
	}
	serial, err := s.ids.NewID()
	if err != nil {
		return "", fmt.Errorf("generate google serial: %w", err)
	}
	classID := domainwallet.FormatGoogleClassID(s.googleClient.IssuerID(), s.env, businessID)
	objectID := domainwallet.FormatGoogleObjectID(s.googleClient.IssuerID(), s.env, serial)

	candidate, err := domainwallet.NewGooglePass(passID, businessID, customerID, serial, objectID, now)
	if err != nil {
		return "", err
	}
	persisted, err := s.passes.UpsertPass(ctx, candidate)
	if err != nil {
		return "", fmt.Errorf("upsert google pass: %w", err)
	}

	snap.LastEventMessage = persisted.LastEventMessage
	snap.UpdatedAt = persisted.UpdatedAt
	snap = domainwallet.NormalizeSnapshot(snap)

	if err := s.googleClient.SyncLoyaltyClass(ctx, classID, snap); err != nil {
		return "", fmt.Errorf("sync google loyalty class: %w", err)
	}
	if err := s.googleClient.SyncLoyaltyObject(ctx, classID, persisted.GoogleObjectID, snap); err != nil {
		return "", fmt.Errorf("sync google loyalty object: %w", err)
	}

	saveURL, err := s.googleClient.SignSaveURL(persisted.GoogleObjectID)
	if err != nil {
		return "", fmt.Errorf("sign google save url: %w", err)
	}
	return saveURL, nil
}

// RegisterAppleDevice registra o actualiza un dispositivo iOS para un pase Apple (RF17).
func (s *Service) RegisterAppleDevice(ctx context.Context, passTypeID, serial, deviceID, pushToken, authToken string) (bool, error) {
	pass, err := s.authenticateApplePass(ctx, passTypeID, serial, authToken)
	if err != nil {
		return false, err
	}
	validDevice, err := domainwallet.ValidateDeviceLibraryID(deviceID)
	if err != nil {
		return false, err
	}
	validPush, err := domainwallet.ValidatePushToken(pushToken)
	if err != nil {
		return false, err
	}
	return s.appleRegs.RegisterAppleDevice(ctx, pass.ID, validDevice, validPush, domainwallet.MaxDevicesPerPass, s.clk.Now().UTC())
}

// ListUpdatedApplePasses lista serialNumbers actualizados de un dispositivo iOS (RF17).
func (s *Service) ListUpdatedApplePasses(ctx context.Context, deviceID, passTypeID string, since *time.Time) ([]string, time.Time, error) {
	if !s.ProviderStatus().AppleEnabled {
		return nil, time.Time{}, ErrWalletProviderUnavailable
	}
	if !equalStringConstantTime(passTypeID, s.applePackager.PassTypeID()) {
		return nil, time.Time{}, nil
	}
	validDevice, err := domainwallet.ValidateDeviceLibraryID(deviceID)
	if err != nil {
		return nil, time.Time{}, err
	}
	return s.appleRegs.ListUpdatedSerialsForDevice(ctx, validDevice, since)
}

// GetLatestApplePass entrega la última versión firmada del .pkpass o indica 304 Not Modified (RF17).
func (s *Service) GetLatestApplePass(ctx context.Context, passTypeID, serial, authToken string, ifModifiedSince *time.Time) ([]byte, time.Time, bool, error) {
	pass, err := s.authenticateApplePass(ctx, passTypeID, serial, authToken)
	if err != nil {
		return nil, time.Time{}, false, err
	}

	lastMod := pass.UpdatedAt.UTC().Truncate(time.Second)
	if ifModifiedSince != nil && !lastMod.After(ifModifiedSince.UTC().Truncate(time.Second)) {
		return nil, lastMod, true, nil
	}

	snap, err := s.snapshots.GetPassSnapshot(ctx, pass.BusinessID, pass.CustomerID, s.clk.Now().UTC())
	if err != nil {
		return nil, time.Time{}, false, err
	}
	snap.LastEventMessage = pass.LastEventMessage
	snap.UpdatedAt = pass.UpdatedAt
	snap = domainwallet.NormalizeSnapshot(snap)

	derivedToken := s.appleDeriver.DeriveToken(pass.SerialNumber, pass.AuthTokenSalt)
	pkpass, err := s.applePackager.BuildPKPass(snap, pass.SerialNumber, derivedToken)
	if err != nil {
		return nil, time.Time{}, false, fmt.Errorf("rebuild pkpass: %w", err)
	}
	return pkpass, lastMod, false, nil
}

// UnregisterAppleDevice elimina el registro de un dispositivo iOS (RF17).
func (s *Service) UnregisterAppleDevice(ctx context.Context, passTypeID, serial, deviceID, authToken string) error {
	pass, err := s.authenticateApplePass(ctx, passTypeID, serial, authToken)
	if err != nil {
		return err
	}
	validDevice, err := domainwallet.ValidateDeviceLibraryID(deviceID)
	if err != nil {
		return err
	}
	return s.appleRegs.UnregisterAppleDevice(ctx, pass.ID, validDevice)
}

// NotifyCustomerPassChanged despacha de forma no bloqueante la actualización de pases de un cliente (RF18).
func (s *Service) NotifyCustomerPassChanged(businessID, customerID, message string, notifyPush bool) {
	if s.dispatcher == nil {
		return
	}
	s.dispatcher.Enqueue("customer_pass_changed", func(ctx context.Context) {
		passes, err := s.passes.ListActivePassesByCustomer(ctx, businessID, customerID)
		if err != nil {
			s.logWarn("list active customer passes failed", "err", err)
			return
		}
		for _, p := range passes {
			s.syncSinglePass(ctx, p, message, notifyPush, "customer_event")
		}
	})
}

// NotifyBusinessPassesChanged despacha la actualización de pases del negocio con granularidad por pase (RF18, ADR 0008).
func (s *Service) NotifyBusinessPassesChanged(businessID string, updateClassOnly bool) {
	if s.dispatcher == nil {
		return
	}
	s.dispatcher.Enqueue("business_passes_fanout", func(ctx context.Context) {
		if s.googleClient != nil {
			s.dispatcher.Enqueue("google_class_sync", func(classCtx context.Context) {
				snap, err := s.snapshots.GetBusinessClassSnapshot(classCtx, businessID, s.clk.Now().UTC())
				if err != nil {
					s.logWarn("load google class snapshot failed", "err", err)
					return
				}
				classID := domainwallet.FormatGoogleClassID(s.googleClient.IssuerID(), s.env, businessID)
				if err := s.googleClient.SyncLoyaltyClass(classCtx, classID, snap); err != nil {
					s.logWarn("sync google loyalty class failed", "err", err)
				}
			})
		}

		passes, err := s.passes.ListActivePassesByBusiness(ctx, businessID, MaxFanOutPassesPerBusiness)
		if err != nil {
			s.logWarn("list active business passes failed", "err", err)
			return
		}
		for _, p := range passes {
			// En cambios de ubicación/marca/clase, Google ya se actualizó en 1 llamada sobre LoyaltyClass.
			if updateClassOnly && p.Platform == domainwallet.PlatformGoogle {
				continue
			}
			passCopy := p
			s.dispatcher.Enqueue("single_pass_sync", func(passCtx context.Context) {
				s.syncSinglePass(passCtx, passCopy, "", false, "business_event")
			})
		}
	})
}

// ProcessExpiringCoupons ejecuta el job interno de notificaciones de cupones próximos a vencer (RF19).
func (s *Service) ProcessExpiringCoupons(ctx context.Context, batchSize int) (ExpiringJobReport, error) {
	if batchSize <= 0 {
		batchSize = DefaultExpiringBatchSize
	}
	if batchSize > MaxExpiringBatchSize {
		batchSize = MaxExpiringBatchSize
	}

	jobCtx, cancel := context.WithTimeout(ctx, expiringJobBudget)
	defer cancel()

	now := s.clk.Now().UTC()
	candidates, err := s.expiryNotifs.ListExpiringCandidates(jobCtx, now, s.expiryWindow, batchSize)
	if err != nil {
		return ExpiringJobReport{}, fmt.Errorf("list expiring coupon candidates: %w", err)
	}

	report := ExpiringJobReport{Evaluated: len(candidates)}
	if len(candidates) == 0 {
		return report, nil
	}

	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		jobs = make(chan ExpiringCandidate)
	)

	workers := expiringWorkerPoolSize
	if len(candidates) < workers {
		workers = len(candidates)
	}

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for cand := range jobs {
				if jobCtx.Err() != nil {
					mu.Lock()
					report.Failed++
					mu.Unlock()
					continue
				}
				outcome := s.processSingleExpiringCandidate(jobCtx, cand)
				mu.Lock()
				switch outcome {
				case "notified":
					report.Notified++
				case "duplicate":
					report.SkippedDuplicate++
				case "quota":
					report.SkippedQuota++
				default:
					report.Failed++
				}
				mu.Unlock()
			}
		}()
	}

	for _, cand := range candidates {
		jobs <- cand
	}
	close(jobs)
	wg.Wait()

	return report, nil
}

func (s *Service) processSingleExpiringCandidate(ctx context.Context, cand ExpiringCandidate) string {
	now := s.clk.Now().UTC()
	isGoogle := cand.Pass.Platform == domainwallet.PlatformGoogle
	if isGoogle && s.googleClient == nil {
		return "failed"
	}
	if !isGoogle && s.apns == nil {
		return "failed"
	}

	claim, err := s.expiryNotifs.ClaimExpiryNotification(
		ctx,
		cand.Pass.ID,
		cand.CouponID,
		isGoogle,
		domainwallet.GoogleMaxPushPer24h,
		now,
	)
	if err != nil {
		s.logWarn("claim expiry notification failed", "err", err)
		return "failed"
	}

	switch claim.Outcome {
	case ClaimDuplicate:
		return "duplicate"
	case ClaimQuotaExceeded:
		return "quota"
	}

	callCtx, cancel := context.WithTimeout(ctx, expiringCallTimeout)
	defer cancel()

	msg := fmt.Sprintf("Tu cupón %s (%s) en %s vence pronto", cand.CouponCode, cand.BenefitLabel, cand.BusinessName)
	var sendErr error
	if isGoogle {
		sendErr = s.googleClient.AddMessage(callCtx, cand.Pass.GoogleObjectID, "Cupón por vencer", msg)
	} else {
		sendErr = s.pushApplePass(callCtx, cand.Pass, msg)
	}

	status := domainwallet.NotificationSent
	result := "notified"
	if sendErr != nil {
		s.logWarn("send expiry wallet push failed", "platform", cand.Pass.Platform, "err", sendErr)
		status = domainwallet.NotificationFailed
		result = "failed"
	}

	if err := s.expiryNotifs.MarkExpiryNotificationStatus(ctx, claim.NotificationID, status, s.clk.Now().UTC()); err != nil {
		s.logWarn("mark expiry notification status failed", "err", err)
	}
	return result
}

func (s *Service) syncSinglePass(ctx context.Context, p domainwallet.Pass, message string, notifyPush bool, reason string) {
	now := s.clk.Now().UTC()
	switch p.Platform {
	case domainwallet.PlatformApple:
		if err := s.pushApplePass(ctx, p, message); err != nil {
			s.logWarn("apple pass push failed", "err", err)
		}
	case domainwallet.PlatformGoogle:
		if s.googleClient == nil {
			return
		}
		snap, err := s.snapshots.GetPassSnapshot(ctx, p.BusinessID, p.CustomerID, now)
		if err != nil {
			s.logWarn("load snapshot for google sync failed", "err", err)
			return
		}
		snap = domainwallet.NormalizeSnapshot(snap)
		classID := domainwallet.FormatGoogleClassID(s.googleClient.IssuerID(), s.env, p.BusinessID)
		if err := s.googleClient.SyncLoyaltyObject(ctx, classID, p.GoogleObjectID, snap); err != nil {
			s.logWarn("sync google loyalty object failed", "err", err)
			return
		}
		if !notifyPush || message == "" {
			return
		}
		allowed, err := s.googleQuota.ReserveGooglePushQuota(ctx, p.ID, reason, domainwallet.GoogleMaxPushPer24h, now)
		if err != nil || !allowed {
			return
		}
		if err := s.googleClient.AddMessage(ctx, p.GoogleObjectID, snap.BusinessName, message); err != nil {
			s.logWarn("google addMessage failed", "err", err)
		}
	}
}

func (s *Service) pushApplePass(ctx context.Context, p domainwallet.Pass, message string) error {
	if err := s.passes.TouchPass(ctx, p.ID, message, s.clk.Now().UTC()); err != nil {
		return fmt.Errorf("touch apple pass: %w", err)
	}
	if s.apns == nil {
		return nil
	}
	tokens, err := s.appleRegs.ListApplePushTokens(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("list apple push tokens: %w", err)
	}
	var lastErr error
	for _, tok := range tokens {
		if err := s.apns.SendPassUpdate(ctx, tok); err != nil {
			if errors.Is(err, ErrAPNsTokenUnregistered) {
				if delErr := s.appleRegs.DeleteAppleDeviceByPushToken(ctx, p.ID, tok); delErr != nil {
					s.logWarn("delete unregistered apple device failed", "err", delErr)
				}
				continue
			}
			lastErr = err
		}
	}
	return lastErr
}

func (s *Service) authenticateApplePass(ctx context.Context, passTypeID, serial, authToken string) (*domainwallet.Pass, error) {
	if !s.ProviderStatus().AppleEnabled {
		return nil, ErrWalletProviderUnavailable
	}
	if !equalStringConstantTime(passTypeID, s.applePackager.PassTypeID()) || authToken == "" {
		return nil, domainwallet.ErrWalletUnauthorized
	}
	pass, err := s.passes.GetBySerial(ctx, serial)
	if err != nil || pass == nil || pass.Platform != domainwallet.PlatformApple {
		return nil, domainwallet.ErrWalletUnauthorized
	}
	if !s.appleDeriver.VerifyToken(authToken, pass.SerialNumber, pass.AuthTokenSalt) {
		return nil, domainwallet.ErrWalletUnauthorized
	}
	return pass, nil
}

func equalStringConstantTime(a, b string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}
