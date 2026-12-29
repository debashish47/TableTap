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

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/database"
	"github.com/tabletap/backend/internal/platform/logger"
	"github.com/tabletap/backend/internal/platform/migrate"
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

	tableRepo := table.NewPostgresRepository(db)
	tableSvc := table.NewService(tableRepo, auditor)
	tableHandler := table.NewHandler(tableSvc)

	srv := server.New(cfg, log, server.Dependencies{
		Pinger:       db,
		StaffService: staffSvc,
		StaffHandler: staffHandler,
		TableHandler: tableHandler,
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
