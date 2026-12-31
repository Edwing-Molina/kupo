// Command api inicia el servidor HTTP principal de Kupo (composition root con DI manual).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	appauth "cupones-app/internal/application/auth"
	appbusiness "cupones-app/internal/application/business"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	appwallet "cupones-app/internal/application/wallet"
	"cupones-app/internal/infrastructure/buildinfo"
	infraclock "cupones-app/internal/infrastructure/clock"
	"cupones-app/internal/infrastructure/config"
	infraemail "cupones-app/internal/infrastructure/email"
	infrahttp "cupones-app/internal/infrastructure/http"
	inframaps "cupones-app/internal/infrastructure/maps"
	"cupones-app/internal/infrastructure/media"
	"cupones-app/internal/infrastructure/postgres"
	"cupones-app/internal/infrastructure/security"
	"cupones-app/internal/infrastructure/storage"
	infrawallet "cupones-app/internal/infrastructure/wallet"
	"cupones-app/internal/infrastructure/wallet/apple"
	"cupones-app/internal/infrastructure/wallet/google"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadFromEnv(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()

	jwtMgr, err := security.NewJWTManager(cfg.JWTSecret)
	if err != nil {
		return fmt.Errorf("init jwt manager: %w", err)
	}
	hasher := security.NewArgon2Hasher()
	clk := infraclock.SystemClock{}
	idGen := infraclock.UUIDGenerator{}
	tokGen := infraclock.CryptoTokenGenerator{}

	txMgr := postgres.NewTxManager(pool)
	bizRepo := postgres.NewBusinessRepo(pool)
	staffRepo := postgres.NewStaffRepo(pool)
	refreshRepo := postgres.NewRefreshTokenRepo(pool)
	custRepo := postgres.NewCustomerRepo(pool)
	loyaltyRepo := postgres.NewLoyaltyRepo(pool)
	couponRepo := postgres.NewCouponRepo(pool)
	redemptionRepo := postgres.NewRedemptionRepo(pool)
	readRepo := postgres.NewReadRepo(pool)
	resetRepo := postgres.NewPasswordResetRepo(pool)
	walletRepo := postgres.NewWalletRepo(pool)

	// Recuperación de contraseña fail-closed en producción (ADR 0006): LogSender prohibido en ENV=production.
	var passwordResetSvc *appauth.PasswordResetService
	switch {
	case cfg.SMTPHost != "":
		mailer := infraemail.NewSMTPSender(infraemail.SMTPConfig{
			Host: cfg.SMTPHost,
			Port: cfg.SMTPPort,
			User: cfg.SMTPUser,
			Pass: cfg.SMTPPass,
			From: cfg.SMTPFrom,
		})
		passwordResetSvc = appauth.NewPasswordResetService(txMgr, staffRepo, custRepo, resetRepo, refreshRepo, hasher, jwtMgr, mailer, clk, idGen, cfg.AppBaseURL)
		passwordResetSvc.SetLogger(logger)
	case cfg.Env != "production":
		mailer := infraemail.NewLogSender(logger)
		passwordResetSvc = appauth.NewPasswordResetService(txMgr, staffRepo, custRepo, resetRepo, refreshRepo, hasher, jwtMgr, mailer, clk, idGen, cfg.AppBaseURL)
		passwordResetSvc.SetLogger(logger)
	default:
		logger.Warn("SMTP_HOST not configured in production; password reset disabled (503 fail-closed)")
	}

	// Proveedores opcionales Apple Wallet y Google Wallet con degradación limpia (ADR 0007 / RNF11).
	walletDispatcher := infrawallet.NewBoundedDispatcher(
		infrawallet.DefaultDispatcherWorkers,
		infrawallet.DefaultDispatcherQueueSize,
		infrawallet.DefaultTaskTimeout,
		logger,
	)

	var (
		applePackager appwallet.ApplePassPackager
		appleDeriver  appwallet.AppleTokenDeriver
		apnsClient    appwallet.APNsClient
		googleClient  appwallet.GoogleWalletClient
	)

	if cfg.AppleWalletConfigured() {
		signer, err := apple.NewPKCS7Signer(cfg.ApplePassCertPEM, cfg.ApplePassKeyPEM, cfg.AppleWWDRCertPEM)
		if err != nil {
			logger.Warn("apple wallet signer initialization failed; provider disabled", "err", err)
		} else if deriver, err := apple.NewHMACTokenDeriver(cfg.WalletTokenSecret); err != nil {
			logger.Warn("apple wallet token deriver failed; provider disabled", "err", err)
		} else {
			applePackager = apple.NewPackager(apple.PackagerConfig{
				PassTypeID:    cfg.ApplePassTypeID,
				TeamID:        cfg.AppleTeamID,
				WebServiceURL: cfg.PublicAPIURL + "/api/v1/wallet/apple",
			}, signer)
			appleDeriver = deriver
			logger.Info("apple wallet pass provider enabled", "pass_type_id", cfg.ApplePassTypeID)

			if cfg.AppleAPNsKeyID != "" && cfg.AppleAPNsKeyPEM != "" {
				apns, err := apple.NewAPNsClient(apple.APNsConfig{
					KeyID:      cfg.AppleAPNsKeyID,
					TeamID:     cfg.AppleTeamID,
					PassTypeID: cfg.ApplePassTypeID,
					KeyPEM:     cfg.AppleAPNsKeyPEM,
					Sandbox:    cfg.AppleAPNsSandbox,
				}, clk)
				if err != nil {
					logger.Warn("apple APNs client initialization failed; push updates disabled", "err", err)
				} else {
					apnsClient = apns
					logger.Info("apple APNs push client enabled", "sandbox", cfg.AppleAPNsSandbox)
				}
			}
		}
	}

	if cfg.GoogleWalletConfigured() {
		origins := cfg.AllowedOrigins
		if len(origins) == 0 && cfg.AppBaseURL != "" {
			origins = []string{cfg.AppBaseURL}
		}
		gc, err := google.NewClient(google.ClientConfig{
			IssuerID:           cfg.GoogleWalletIssuerID,
			ServiceAccountJSON: cfg.GoogleWalletSAJSON,
			Origins:            origins,
			LogoURL:            cfg.GoogleWalletLogoURL,
			AppBaseURL:         cfg.AppBaseURL,
		}, clk)
		if err != nil {
			logger.Warn("google wallet client initialization failed; provider disabled", "err", err)
		} else {
			googleClient = gc
			logger.Info("google wallet pass provider enabled", "issuer_id", cfg.GoogleWalletIssuerID)
		}
	}

	walletSvc := appwallet.NewService(appwallet.ServiceDeps{
		Passes:        walletRepo,
		AppleRegs:     walletRepo,
		GoogleQuota:   walletRepo,
		ExpiryNotifs:  walletRepo,
		Snapshots:     walletRepo,
		ApplePackager: applePackager,
		AppleDeriver:  appleDeriver,
		APNs:          apnsClient,
		GoogleClient:  googleClient,
		Dispatcher:    walletDispatcher,
		Clock:         clk,
		IDs:           idGen,
		Logger:        logger,
		Config: appwallet.Config{
			Env:               cfg.Env,
			ExpiryAlertWindow: cfg.WalletExpiryAlertWindow,
		},
	})

	authSvc := appauth.NewService(txMgr, bizRepo, staffRepo, refreshRepo, hasher, clk, idGen)
	sessionSvc := appauth.NewSessionService(txMgr, staffRepo, custRepo, refreshRepo, hasher, jwtMgr, clk, idGen, security.RefreshTokenTTL)
	businessProfileSvc := appbusiness.NewProfileService(bizRepo, walletSvc)
	businessProfileSvc.SetMapsURLResolver(inframaps.NewResolver())
	if cfg.S3Configured() {
		s3Client, err := storage.NewS3Client(storage.S3Config{
			Endpoint:      cfg.S3Endpoint,
			Region:        cfg.S3Region,
			Bucket:        cfg.S3Bucket,
			AccessKeyID:   cfg.S3AccessKeyID,
			SecretKey:     cfg.S3SecretAccessKey,
			PublicBaseURL: cfg.S3PublicBaseURL,
		}, clk)
		if err != nil {
			logger.Warn("s3 object storage initialization failed; asset uploads disabled", "err", err)
		} else {
			businessProfileSvc.SetAssetDependencies(s3Client, media.NewProcessor(), logger)
			logger.Info("s3 object storage enabled", "bucket", cfg.S3Bucket, "region", cfg.S3Region)
		}
	}
	customerSvc := appcustomer.NewService(txMgr, custRepo, custRepo, hasher, clk, idGen)
	loyaltySvc := apployalty.NewService(txMgr, bizRepo, loyaltyRepo, loyaltyRepo, couponRepo, custRepo, clk, idGen, tokGen)
	loyaltySvc.SetWalletNotifier(walletSvc)
	couponSvc := appcoupon.NewService(txMgr, couponRepo, redemptionRepo, custRepo, clk, idGen)
	couponSvc.SetWalletNotifier(walletSvc)

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:                cfg.Env,
		Logger:             logger,
		Clock:              clk,
		DBPinger:           pool,
		TokenVerifier:      jwtMgr,
		StaffStatus:        staffRepo,
		AuthService:        authSvc,
		SessionService:     sessionSvc,
		PasswordResetSvc:   passwordResetSvc,
		BusinessProfileSvc: businessProfileSvc,
		CustomerSvc:        customerSvc,
		LoyaltySvc:         loyaltySvc,
		CouponSvc:          couponSvc,
		WalletSvc:          walletSvc,
		PortalReader:       readRepo,
		SummaryReader:      readRepo,
		CookieSecure:       cfg.CookieSecure,
		EnableSwagger:      cfg.EnableSwagger,
		AllowedOrigins:     cfg.AllowedOrigins,
		TrustProxy:         cfg.TrustProxy,
		TrustedProxyHops:   cfg.TrustedProxyHops,
		InternalJobSecret:  cfg.InternalJobSecret,
	})

	if cfg.EnableSwagger {
		logger.Info("swagger ui enabled", "url", "/docs/", "spec", "/docs/openapi.yaml")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	info := buildinfo.Current()
	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting http server",
			"env", cfg.Env,
			"addr", cfg.HTTPAddr,
			"version", info.Version,
			"commit", info.Commit,
			"build_date", info.BuildDate,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down http server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	// Drenado acotado del dispatcher de Wallet antes de cerrar pool PostgreSQL (ADR 0008).
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer drainCancel()
	if err := walletDispatcher.Shutdown(drainCtx); err != nil {
		logger.Warn("wallet dispatcher shutdown timed out", "err", err)
	}

	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}
