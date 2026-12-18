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
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	"cupones-app/internal/infrastructure/buildinfo"
	infraclock "cupones-app/internal/infrastructure/clock"
	"cupones-app/internal/infrastructure/config"
	infraemail "cupones-app/internal/infrastructure/email"
	infrahttp "cupones-app/internal/infrastructure/http"
	"cupones-app/internal/infrastructure/postgres"
	"cupones-app/internal/infrastructure/security"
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

	var mailer appauth.EmailSender
	if cfg.SMTPHost != "" {
		mailer = infraemail.NewSMTPSender(infraemail.SMTPConfig{
			Host: cfg.SMTPHost,
			Port: cfg.SMTPPort,
			User: cfg.SMTPUser,
			Pass: cfg.SMTPPass,
			From: cfg.SMTPFrom,
		})
	} else {
		mailer = infraemail.NewLogSender(logger)
	}

	authSvc := appauth.NewService(txMgr, bizRepo, staffRepo, refreshRepo, hasher, clk, idGen)
	sessionSvc := appauth.NewSessionService(txMgr, staffRepo, custRepo, refreshRepo, hasher, jwtMgr, clk, idGen, security.RefreshTokenTTL)
	passwordResetSvc := appauth.NewPasswordResetService(txMgr, staffRepo, custRepo, resetRepo, refreshRepo, hasher, jwtMgr, mailer, clk, idGen, cfg.AppBaseURL)
	customerSvc := appcustomer.NewService(txMgr, custRepo, custRepo, hasher, clk, idGen)
	loyaltySvc := apployalty.NewService(txMgr, bizRepo, loyaltyRepo, loyaltyRepo, couponRepo, custRepo, clk, idGen, tokGen)
	couponSvc := appcoupon.NewService(txMgr, couponRepo, redemptionRepo, custRepo, clk, idGen)

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:              cfg.Env,
		Logger:           logger,
		Clock:            clk,
		DBPinger:         pool,
		TokenVerifier:    jwtMgr,
		StaffStatus:      staffRepo,
		AuthService:      authSvc,
		SessionService:   sessionSvc,
		PasswordResetSvc: passwordResetSvc,
		CustomerSvc:      customerSvc,
		LoyaltySvc:       loyaltySvc,
		CouponSvc:        couponSvc,
		PortalReader:     readRepo,
		SummaryReader:    readRepo,
		CookieSecure:     cfg.CookieSecure,
		EnableSwagger:    cfg.EnableSwagger,
		AllowedOrigins:   cfg.AllowedOrigins,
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

	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}
