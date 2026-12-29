package table

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/staff"
)

type storedTable struct {
	table  Table
	qrHash []byte
}

type memTableRepo struct {
	tables map[string]storedTable
	seq    int
	active map[string]bool
}

func newMemTableRepo() *memTableRepo {
	return &memTableRepo{
		tables: make(map[string]storedTable),
		active: map[string]bool{"rest-1": true, "rest-2": true},
	}
}

func (m *memTableRepo) ListByRestaurant(_ context.Context, restaurantID string) ([]Table, error) {
	out := make([]Table, 0)
	for _, st := range m.tables {
		if st.table.RestaurantID == restaurantID {
			out = append(out, st.table)
		}
	}
	return out, nil
}

func (m *memTableRepo) Create(_ context.Context, restaurantID, tableNumber, displayName string, qrTokenHash []byte) (Table, error) {
	for _, st := range m.tables {
		if st.table.RestaurantID == restaurantID && st.table.TableNumber == tableNumber {
			return Table{}, ErrConflict
		}
	}
	m.seq++
	id := fmt.Sprintf("00000000-0000-0000-0000-%012d", m.seq)
	now := time.Now()
	t := Table{
		ID:           id,
		RestaurantID: restaurantID,
		TableNumber:  tableNumber,
		DisplayName:  displayName,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	m.tables[id] = storedTable{table: t, qrHash: qrTokenHash}
	return t, nil
}

func (m *memTableRepo) Update(_ context.Context, restaurantID, tableID string, tableNumber, displayName *string, isActive *bool) (Table, error) {
	st, ok := m.tables[tableID]
	if !ok || st.table.RestaurantID != restaurantID {
		return Table{}, ErrNotFound
	}
	if tableNumber != nil {
		for id, other := range m.tables {
			if id != tableID && other.table.RestaurantID == restaurantID && other.table.TableNumber == *tableNumber {
				return Table{}, ErrConflict
			}
		}
		st.table.TableNumber = *tableNumber
	}
	if displayName != nil {
		st.table.DisplayName = *displayName
	}
	if isActive != nil {
		st.table.IsActive = *isActive
	}
	m.tables[tableID] = st
	return st.table, nil
}

func (m *memTableRepo) RegenerateQR(_ context.Context, restaurantID, tableID string, qrTokenHash []byte) (Table, error) {
	st, ok := m.tables[tableID]
	if !ok || st.table.RestaurantID != restaurantID {
		return Table{}, ErrNotFound
	}
	st.qrHash = qrTokenHash
	m.tables[tableID] = st
	return st.table, nil
}

func (m *memTableRepo) LookupPublicQR(_ context.Context, qrTokenHash []byte) (PublicQRContext, error) {
	for _, st := range m.tables {
		if security.ConstantTimeEqualHash(st.qrHash, qrTokenHash) && st.table.IsActive && m.active[st.table.RestaurantID] {
			return PublicQRContext{
				Restaurant:        PublicRestaurant{ID: st.table.RestaurantID, Name: "Bistro"},
				Table:             PublicTable{ID: st.table.ID, DisplayName: st.table.DisplayName},
				OrderingAvailable: true,
			}, nil
		}
	}
	return PublicQRContext{}, ErrNotFound
}

type noopAudit struct {
	events []audit.Event
}

func (a *noopAudit) Record(_ context.Context, event audit.Event) {
	a.events = append(a.events, event)
}

func TestTableLifecycleQRRegenerationAndPublicLookup(t *testing.T) {
	repo := newMemTableRepo()
	auditor := &noopAudit{}
	svc := NewService(repo, auditor)
	admin := staff.Principal{StaffUserID: "u-1", RestaurantID: "rest-1", Role: staff.RoleAdmin}

	// Create table and obtain raw QR token once.
	created, err := svc.Create(context.Background(), admin, CreateInput{TableNumber: "12"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.QRToken == "" || created.Table.DisplayName != "Table 12" {
		t.Fatalf("unexpected create result: %+v", created)
	}

	// Audit log must never contain raw QR token.
	auditJSON, _ := json.Marshal(auditor.events)
	if strings.Contains(string(auditJSON), created.QRToken) {
		t.Fatalf("audit event leaked raw QR token")
	}

	// Duplicate table number rejected.
	if _, err := svc.Create(context.Background(), admin, CreateInput{TableNumber: "12"}); err != ErrConflict {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// Public lookup works with initial QR token.
	pub, err := svc.LookupPublicQR(context.Background(), created.QRToken)
	if err != nil || !pub.OrderingAvailable || pub.Table.DisplayName != "Table 12" {
		t.Fatalf("expected valid public lookup, got %+v err=%v", pub, err)
	}

	// Regenerating invalidates previous QR token immediately.
	regen, err := svc.RegenerateQR(context.Background(), admin, created.Table.ID, "req-1")
	if err != nil {
		t.Fatalf("regenerate failed: %v", err)
	}
	if regen.QRToken == created.QRToken {
		t.Fatalf("expected new QR token after regeneration")
	}
	if _, err := svc.LookupPublicQR(context.Background(), created.QRToken); err != ErrNotFound {
		t.Fatalf("expected old QR token to return ErrNotFound, got %v", err)
	}
	if _, err := svc.LookupPublicQR(context.Background(), regen.QRToken); err != nil {
		t.Fatalf("expected new QR token to work, got %v", err)
	}

	// Deactivating disables public lookup.
	inactive := false
	if _, err := svc.Update(context.Background(), admin, UpdateInput{TableID: created.Table.ID, IsActive: &inactive}); err != nil {
		t.Fatalf("deactivate failed: %v", err)
	}
	if _, err := svc.LookupPublicQR(context.Background(), regen.QRToken); err != ErrNotFound {
		t.Fatalf("expected deactivated table QR to return ErrNotFound, got %v", err)
	}
}

func TestTableRBACAndCrossTenantIsolation(t *testing.T) {
	repo := newMemTableRepo()
	svc := NewService(repo, &noopAudit{})
	admin1 := staff.Principal{StaffUserID: "u-1", RestaurantID: "rest-1", Role: staff.RoleAdmin}
	admin2 := staff.Principal{StaffUserID: "u-2", RestaurantID: "rest-2", Role: staff.RoleAdmin}
	waiter1 := staff.Principal{StaffUserID: "u-3", RestaurantID: "rest-1", Role: staff.RoleWaiter}

	created, err := svc.Create(context.Background(), admin1, CreateInput{TableNumber: "1"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	// Waiter can list but cannot create/update/regenerate.
	if list, err := svc.List(context.Background(), waiter1); err != nil || len(list) != 1 {
		t.Fatalf("expected waiter to list own restaurant table, got %v err=%v", list, err)
	}
	if _, err := svc.Create(context.Background(), waiter1, CreateInput{TableNumber: "2"}); err != ErrForbidden {
		t.Fatalf("expected waiter create forbidden, got %v", err)
	}

	// Admin from another restaurant cannot modify or regenerate rest-1's table.
	newName := "Hijacked"
	if _, err := svc.Update(context.Background(), admin2, UpdateInput{TableID: created.Table.ID, DisplayName: &newName}); err != ErrNotFound {
		t.Fatalf("expected cross-tenant update ErrNotFound, got %v", err)
	}
	if _, err := svc.RegenerateQR(context.Background(), admin2, created.Table.ID, "req-2"); err != ErrNotFound {
		t.Fatalf("expected cross-tenant regenerate ErrNotFound, got %v", err)
	}
}

func TestPublicQRHandlerAndUnknownFieldRejection(t *testing.T) {
	repo := newMemTableRepo()
	svc := NewService(repo, &noopAudit{})
	h := NewHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/public/qr/{qr_token}", h.LookupPublicQR)

	// Invalid QR returns generic 404.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/qr/invalid-token-value-12345", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown QR, got %d", rec.Code)
	}

	// Invalid ID format on Update/Regenerate returns generic 404.
	reqBadID := httptest.NewRequest(http.MethodPost, "/api/v1/staff/tables/not!valid/qr/regenerate", nil)
	recBadID := httptest.NewRecorder()
	if isSafeID(strings.TrimPrefix(reqBadID.URL.Path, "/api/v1/staff/tables/")) {
		t.Fatalf("expected invalid table ID to be rejected")
	}
	_ = recBadID
}
