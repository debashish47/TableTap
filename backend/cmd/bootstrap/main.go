package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/database"
	"github.com/tabletap/backend/internal/platform/logger"
	"github.com/tabletap/backend/internal/platform/migrate"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/restaurant"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/migrations"
)

// Controlled one-time bootstrap CLI for creating the initial restaurant and ADMIN account.
// No unauthenticated public signup endpoint is exposed.
func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		os.Exit(1)
	}
	log := logger.New(cfg.LogLevel)

	restName := strings.TrimSpace(os.Getenv("BOOTSTRAP_RESTAURANT_NAME"))
	restSlug := strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_RESTAURANT_SLUG")))
	currency := strings.ToUpper(strings.TrimSpace(os.Getenv("BOOTSTRAP_CURRENCY")))
	if currency == "" {
		currency = "INR"
	}
	timezone := strings.TrimSpace(os.Getenv("BOOTSTRAP_TIMEZONE"))
	if timezone == "" {
		timezone = "Asia/Kolkata"
	}

	adminName := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME"))
	adminPhoneRaw := os.Getenv("BOOTSTRAP_ADMIN_PHONE")
	adminPassword := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")

	if restName == "" || !restaurant.IsValidSlug(restSlug) || len(currency) != 3 || adminName == "" {
		fmt.Fprintln(os.Stderr, "required: BOOTSTRAP_RESTAURANT_NAME, BOOTSTRAP_RESTAURANT_SLUG (kebab-case), BOOTSTRAP_ADMIN_NAME, BOOTSTRAP_ADMIN_PHONE, BOOTSTRAP_ADMIN_PASSWORD")
		os.Exit(1)
	}
	adminPhone, err := security.NormalizeE164(adminPhoneRaw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid BOOTSTRAP_ADMIN_PHONE: %v\n", err)
		os.Exit(1)
	}
	passwordHash, err := security.HashPassword(adminPassword)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid BOOTSTRAP_ADMIN_PASSWORD: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := database.Open(ctx, cfg)
	if err != nil {
		log.Error("failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer db.Close()

	if _, err := migrate.Up(ctx, db, migrations.FS); err != nil {
		log.Error("migration failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	restRepo := restaurant.NewPostgresRepository(db)
	rest, err := restRepo.Create(ctx, restName, restSlug, currency, timezone)
	if err != nil {
		if errors.Is(err, restaurant.ErrConflict) {
			log.Error("bootstrap aborted: restaurant slug already exists", slog.String("restaurant_slug", restSlug))
			os.Exit(1)
		}
		log.Error("failed to create restaurant", slog.String("error", err.Error()))
		os.Exit(1)
	}

	staffRepo := staff.NewPostgresRepository(db)
	admin, err := staffRepo.CreateUser(ctx, rest.ID, adminName, adminPhone, staff.RoleAdmin, passwordHash)
	if err != nil {
		log.Error("failed to create initial admin", slog.String("error", err.Error()))
		os.Exit(1)
	}

	auditor := audit.NewPostgresRecorder(db, log)
	auditor.Record(ctx, audit.Event{
		RestaurantID: &rest.ID,
		ActorType:    audit.ActorSystem,
		Action:       "restaurant.bootstrapped",
		TargetType:   strPtr("staff"),
		TargetID:     &admin.ID,
		Outcome:      audit.OutcomeSuccess,
		Metadata:     map[string]any{"restaurant_slug": rest.Slug},
	})

	log.Info("bootstrap completed",
		slog.String("restaurant_id", rest.ID),
		slog.String("restaurant_slug", rest.Slug),
		slog.String("admin_id", admin.ID),
	)
}

func strPtr(s string) *string { return &s }
