package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/menu"
	"github.com/tabletap/backend/internal/notification"
	"github.com/tabletap/backend/internal/order"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/database"
	"github.com/tabletap/backend/internal/platform/logger"
	"github.com/tabletap/backend/internal/platform/migrate"
	"github.com/tabletap/backend/internal/realtime"
	"github.com/tabletap/backend/internal/restaurant"
	"github.com/tabletap/backend/internal/server"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/internal/table"
	"github.com/tabletap/backend/migrations"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "apply pending database migrations and exit")
	migrateDown := flag.Bool("migrate-down", false, "roll back the latest database migration and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg)
	if err != nil {
		log.Error("failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			log.Warn("error closing database", slog.String("error", closeErr.Error()))
		}
	}()

	if *migrateDown {
		version, err := migrate.Down(ctx, db, migrations.FS)
		if err != nil {
			log.Error("migration rollback failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		log.Info("migration rollback completed", slog.Int64("rolled_back_version", version))
		return
	}

	if *migrateOnly || cfg.DBAutoMigrate {
		applied, err := migrate.Up(ctx, db, migrations.FS)
		if err != nil {
			log.Error("migration failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		log.Info("migrations applied", slog.Int("count", applied))
		if *migrateOnly {
			return
		}
	}

	auditor := audit.NewPostgresRecorder(db, log)
	restRepo := restaurant.NewPostgresRepository(db)
	staffRepo := staff.NewPostgresRepository(db)
	staffSvc := staff.NewService(staffRepo, restRepo, auditor, cfg.StaffSessionTTL)
	staffHandler := staff.NewHandler(staffSvc, staff.HandlerConfig{
		SessionCookieName:    cfg.StaffCookieName,
		CSRFCookieName:       cfg.CSRFCookieName,
		SecureCookies:        cfg.IsProduction(),
		LoginRateLimitPerMin: cfg.LoginRateLimitPerMin,
	})

	var otpSender notification.OTPSender
	switch cfg.OTPProvider {
	case "local":
		if cfg.IsProduction() {
			log.Error("local OTP provider is forbidden in production")
			os.Exit(1)
		}
		log.Warn("using local dev OTP provider; codes will be printed to stdout for local testing only")
		otpSender = notification.NewLocalDevOTPSender(os.Stdout)
	default:
		log.Error("unsupported OTP_PROVIDER configured", slog.String("provider", cfg.OTPProvider))
		os.Exit(1)
	}

	identityRepo := identity.NewPostgresRepository(db)
	identitySvc := identity.NewService(identityRepo, otpSender, auditor, identity.ServiceConfig{
		HMACSecret:     cfg.OTPHMACSecret,
		OTPTTL:         cfg.OTPTTL,
		ResendCooldown: cfg.OTPResendCooldown,
		MaxAttempts:    cfg.OTPMaxAttempts,
		SessionTTL:     cfg.CustomerSessionTTL,
	})
	identityHandler := identity.NewHandler(identitySvc, identity.HandlerConfig{
		SessionCookieName: cfg.CustomerCookieName,
		CSRFCookieName:    cfg.CustomerCSRFCookieName,
		SecureCookies:     cfg.IsProduction(),
	})

	realtimeHub := realtime.NewHub(500)
	realtimeHandler := realtime.NewHandler(realtimeHub, cfg.AllowedOrigins, log)

	tableRepo := table.NewPostgresRepository(db)
	tableSvc := table.NewService(tableRepo, auditor)
	tableHandler := table.NewHandler(tableSvc)

	sessionRepo := table.NewPostgresSessionRepository(db)
	sessionSvc := table.NewSessionService(sessionRepo, auditor, table.SessionServiceConfig{
		HMACSecret:  cfg.OTPHMACSecret,
		KeyTTL:      cfg.ActivationKeyTTL,
		MaxAttempts: cfg.ActivationKeyMaxAttempt,
	})
	sessionHandler := table.NewSessionHandler(sessionSvc, realtimeHub)

	menuRepo := menu.NewPostgresRepository(db)
	menuSvc := menu.NewService(menuRepo, auditor)
	menuHandler := menu.NewHandler(menuSvc, func(ctx context.Context, customerID string) (string, error) {
		view, err := sessionRepo.GetCurrentGuestSession(ctx, customerID)
		if err != nil {
			return "", err
		}
		return view.RestaurantID, nil
	})

	orderRepo := order.NewPostgresRepository(db)
	orderSvc := order.NewService(orderRepo, auditor, order.DefaultTaxBPS)
	orderHandler := order.NewHandler(orderSvc, realtimeHub)

	srv := server.New(cfg, log, server.Dependencies{
		Pinger:          db,
		StaffService:    staffSvc,
		StaffHandler:    staffHandler,
		IdentityService: identitySvc,
		IdentityHandler: identityHandler,
		TableHandler:    tableHandler,
		SessionHandler:  sessionHandler,
		MenuHandler:     menuHandler,
		OrderHandler:    orderHandler,
		RealtimeHandler: realtimeHandler,
	})

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server starting",
			slog.String("env", cfg.AppEnv),
			slog.String("addr", cfg.HTTPAddr),
		)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("http server stopped cleanly")
}
