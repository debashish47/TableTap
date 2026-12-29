package internal_test

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/menu"
	"github.com/tabletap/backend/internal/notification"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/migrate"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/restaurant"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/internal/table"
	"github.com/tabletap/backend/migrations"
)

type testOTPSender struct {
	mu   sync.Mutex
	code string
}

func (s *testOTPSender) SendOTP(_ context.Context, msg notification.OTPMessage) (notification.OTPDeliveryResult, error) {
	s.mu.Lock()
	s.code = msg.Code
	s.mu.Unlock()
	return notification.OTPDeliveryResult{ProviderReference: "it-ref", Status: "SENT"}, nil
}

func (s *testOTPSender) lastCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.code
}

// TestPostgresEndToEndPhases1And2 exercises real PostgreSQL migrations, constraints,
// tenant isolation, OTP single-use, and concurrent activation-key consumption.
// Runs when TEST_DATABASE_URL is set.
func TestPostgresEndToEndPhases1And2(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live PostgreSQL integration test")
	}

	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping db: %v", err)
	}

	// Clean slate inside test database.
	if _, err := db.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset public schema: %v", err)
	}

	applied, err := migrate.Up(ctx, db, migrations.FS)
	if err != nil {
		t.Fatalf("migrate.Up failed: %v", err)
	}
	if applied != 4 {
		t.Fatalf("expected 4 migrations applied, got %d", applied)
	}
	appliedAgain, err := migrate.Up(ctx, db, migrations.FS)
	if err != nil || appliedAgain != 0 {
		t.Fatalf("expected idempotent migrate.Up (0 applied), got %d err=%v", appliedAgain, err)
	}

	auditor := audit.NewPostgresRecorder(db, nil)
	restRepo := restaurant.NewPostgresRepository(db)
	rest1, err := restRepo.Create(ctx, "Spice Garden", "spice-garden", "INR", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("create rest1: %v", err)
	}
	rest2, err := restRepo.Create(ctx, "Coastal Kitchen", "coastal-kitchen", "INR", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("create rest2: %v", err)
	}
	if _, err := restRepo.Create(ctx, "Dup", "spice-garden", "INR", "Asia/Kolkata"); err != restaurant.ErrConflict {
		t.Fatalf("expected restaurant slug conflict, got %v", err)
	}

	staffRepo := staff.NewPostgresRepository(db)
	staffSvc := staff.NewService(staffRepo, restRepo, auditor, time.Hour)
	adminHash, err := security.HashPassword("AdminSecretPass1!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	admin1, err := staffRepo.CreateUser(ctx, rest1.ID, "Ada", "+919900000001", staff.RoleAdmin, adminHash)
	if err != nil {
		t.Fatalf("create admin1: %v", err)
	}
	_, err = staffRepo.CreateUser(ctx, rest2.ID, "Eve", "+919900000001", staff.RoleAdmin, adminHash)
	if err != nil {
		t.Fatalf("expected same phone allowed in different restaurant, got %v", err)
	}
	login1, err := staffSvc.Login(ctx, staff.LoginInput{
		RestaurantSlug: "spice-garden",
		PhoneNumber:    "+919900000001",
		Password:       "AdminSecretPass1!",
	})
	if err != nil {
		t.Fatalf("admin1 login: %v", err)
	}
	if login1.Principal.StaffUserID != admin1.ID {
		t.Fatalf("unexpected principal: %+v", login1.Principal)
	}
	staffList, err := staffSvc.ListStaff(ctx, login1.Principal)
	if err != nil || len(staffList) != 1 {
		t.Fatalf("expected only 1 staff in rest1, got %d err=%v", len(staffList), err)
	}

	tableRepo := table.NewPostgresRepository(db)
	tableSvc := table.NewService(tableRepo, auditor)
	tRes, err := tableSvc.Create(ctx, login1.Principal, table.CreateInput{TableNumber: "12"})
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := tableSvc.Create(ctx, login1.Principal, table.CreateInput{TableNumber: "12"}); err != table.ErrConflict {
		t.Fatalf("expected duplicate table conflict, got %v", err)
	}
	pub, err := tableSvc.LookupPublicQR(ctx, tRes.QRToken)
	if err != nil || pub.Restaurant.Name != "Spice Garden" {
		t.Fatalf("public qr lookup failed: %+v err=%v", pub, err)
	}

	// Customer registration + OTP verification.
	otpSender := &testOTPSender{}
	idRepo := identity.NewPostgresRepository(db)
	idSvc := identity.NewService(idRepo, otpSender, auditor, identity.ServiceConfig{
		HMACSecret:     []byte("integration-test-hmac-secret-0123"),
		OTPTTL:         5 * time.Minute,
		ResendCooldown: 0,
		MaxAttempts:    5,
		SessionTTL:     time.Hour,
	})
	regA, err := idSvc.Register(ctx, identity.RegisterInput{Name: "Aarav", PhoneNumber: "+919876500001", DateOfBirth: "1998-04-12"})
	if err != nil {
		t.Fatalf("register guest A: %v", err)
	}
	verA, err := idSvc.VerifyOTP(ctx, regA.VerificationID, otpSender.lastCode(), "it-1")
	if err != nil {
		t.Fatalf("verify guest A: %v", err)
	}
	regB, err := idSvc.Register(ctx, identity.RegisterInput{Name: "Diya", PhoneNumber: "+919876500002", DateOfBirth: "1999-09-21"})
	if err != nil {
		t.Fatalf("register guest B: %v", err)
	}
	verB, err := idSvc.VerifyOTP(ctx, regB.VerificationID, otpSender.lastCode(), "it-2")
	if err != nil {
		t.Fatalf("verify guest B: %v", err)
	}

	// Waiter issues one key and TWO guests race concurrently to consume it.
	sessRepo := table.NewPostgresSessionRepository(db)
	sessSvc := table.NewSessionService(sessRepo, auditor, table.SessionServiceConfig{
		HMACSecret:  []byte("integration-test-hmac-secret-0123"),
		KeyTTL:      5 * time.Minute,
		MaxAttempts: 5,
	})
	actA, err := sessSvc.ActivateTable(ctx, login1.Principal, tRes.Table.ID, 300, "it-3")
	if err != nil {
		t.Fatalf("activate table: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, e := sessSvc.JoinTable(ctx, verA.Principal, tRes.QRToken, actA.ActivationKey, "it-race-a")
		errs <- e
	}()
	go func() {
		defer wg.Done()
		_, e := sessSvc.JoinTable(ctx, verB.Principal, tRes.QRToken, actA.ActivationKey, "it-race-b")
		errs <- e
	}()
	wg.Wait()
	close(errs)

	successCount := 0
	for e := range errs {
		if e == nil {
			successCount++
		}
	}
	if successCount != 1 {
		t.Fatalf("expected exactly 1 concurrent consumer to succeed with single-use key, got %d", successCount)
	}

	// Issue a second key on the same active session, then close the session.
	actB, err := sessSvc.ActivateTable(ctx, login1.Principal, tRes.Table.ID, 300, "it-4")
	if err != nil {
		t.Fatalf("issue second key: %v", err)
	}
	if actB.TableSessionID != actA.TableSessionID {
		t.Fatalf("expected same active table session ID")
	}
	if err := sessSvc.CloseSession(ctx, login1.Principal, actA.TableSessionID, "it-5"); err != nil {
		t.Fatalf("close session: %v", err)
	}
	if _, err := sessSvc.GetCurrentSession(ctx, verA.Principal); err != table.ErrNoActiveSession {
		t.Fatalf("expected no active session for guest A after close, got %v", err)
	}
	if _, err := sessSvc.GetCurrentSession(ctx, verB.Principal); err != table.ErrNoActiveSession {
		t.Fatalf("expected no active session for guest B after close, got %v", err)
	}

	// Phase 3: Menu management, customization rules, and cross-tenant isolation.
	menuRepo := menu.NewPostgresRepository(db)
	menuSvc := menu.NewService(menuRepo, auditor)

	login2, err := staffSvc.Login(ctx, staff.LoginInput{
		RestaurantSlug: "coastal-kitchen",
		PhoneNumber:    "+919900000001",
		Password:       "AdminSecretPass1!",
	})
	if err != nil {
		t.Fatalf("admin2 login: %v", err)
	}

	cat, err := menuSvc.CreateCategory(ctx, login1.Principal, "Burgers", 1, "it-m1")
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	if _, err := menuSvc.CreateCategory(ctx, login1.Principal, "Burgers", 2, "it-m2"); err != menu.ErrConflict {
		t.Fatalf("expected duplicate category conflict, got %v", err)
	}

	item, err := menuSvc.CreateItem(ctx, login1.Principal, menu.CreateItemInput{
		CategoryID:   cat.ID,
		Name:         "Classic Cheese Burger",
		Description:  "Grilled patty with cheese",
		PriceMinor:   18000,
		DisplayOrder: 1,
		RequestID:    "it-m3",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	// Cross-tenant admin cannot create an item in rest1's category or view rest1's item.
	if _, err := menuSvc.CreateItem(ctx, login2.Principal, menu.CreateItemInput{
		CategoryID: cat.ID, Name: "Evil", PriceMinor: 100, RequestID: "it-m4",
	}); err != menu.ErrNotFound {
		t.Fatalf("expected cross-tenant category rejection, got %v", err)
	}
	if _, err := menuSvc.GetGuestItemDetail(ctx, rest2.ID, item.ID); err != menu.ErrNotFound {
		t.Fatalf("expected cross-tenant item detail ErrNotFound, got %v", err)
	}

	group, err := menuSvc.CreateCustomizationGroup(ctx, login1.Principal, menu.CreateGroupInput{
		ItemID: item.ID, Name: "Size", SelectionType: menu.SelectionSingle, MinSelect: 1, MaxSelect: 1, IsRequired: true, RequestID: "it-m5",
	})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if _, err := menuSvc.CreateCustomizationOption(ctx, login1.Principal, menu.CreateOptionInput{
		GroupID: group.ID, Name: "Large", PriceDeltaMinor: 5000, IsAvailable: true, RequestID: "it-m6",
	}); err != nil {
		t.Fatalf("create option: %v", err)
	}

	// Unavailable item disappears from guest menu.
	if _, err := menuSvc.SetItemAvailability(ctx, login1.Principal, item.ID, false, "it-m7"); err != nil {
		t.Fatalf("toggle availability: %v", err)
	}
	guestMenu, err := menuSvc.GetGuestMenu(ctx, rest1.ID, "", "")
	if err != nil || len(guestMenu.Categories) != 1 || len(guestMenu.Categories[0].Items) != 0 {
		t.Fatalf("expected unavailable item hidden from guest menu, got %+v err=%v", guestMenu, err)
	}
}
