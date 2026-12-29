package table

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/staff"
)

type memSession struct {
	id           string
	restaurantID string
	tableID      string
	status       string
}

type memKey struct {
	rec      ActiveKeyRecord
	consumed bool
	revoked  bool
}

type memMember struct {
	id        string
	sessionID string
	custID    string
	revoked   bool
}

type memSessionRepo struct {
	tables map[string]struct {
		restID, display string
		qrHash          []byte
		active          bool
	}
	sessions map[string]memSession
	keys     map[string]memKey
	members  map[string]memMember
	seq      int
}

func newMemSessionRepo() *memSessionRepo {
	return &memSessionRepo{
		tables: make(map[string]struct {
			restID, display string
			qrHash          []byte
			active          bool
		}),
		sessions: make(map[string]memSession),
		keys:     make(map[string]memKey),
		members:  make(map[string]memMember),
	}
}

func (m *memSessionRepo) GetOrCreateActiveSession(_ context.Context, restID, tableID, _ string) (SessionContext, error) {
	t, ok := m.tables[tableID]
	if !ok || t.restID != restID {
		return SessionContext{}, ErrNotFound
	}
	if !t.active {
		return SessionContext{}, ErrTableUnavailable
	}
	for _, s := range m.sessions {
		if s.tableID == tableID && s.status == SessionStatusActive {
			return SessionContext{SessionID: s.id, RestaurantID: restID, TableID: tableID}, nil
		}
	}
	m.seq++
	id := fmt.Sprintf("ts-%d", m.seq)
	m.sessions[id] = memSession{id: id, restaurantID: restID, tableID: tableID, status: SessionStatusActive}
	return SessionContext{SessionID: id, RestaurantID: restID, TableID: tableID}, nil
}

func (m *memSessionRepo) CreateActivationKey(_ context.Context, sessionID string, keyHash []byte, expiresAt time.Time, maxAttempts int, _ string) error {
	s := m.sessions[sessionID]
	m.seq++
	id := fmt.Sprintf("ak-%d", m.seq)
	m.keys[id] = memKey{
		rec: ActiveKeyRecord{
			ID:             id,
			TableSessionID: sessionID,
			RestaurantID:   s.restaurantID,
			TableID:        s.tableID,
			KeyHash:        keyHash,
			ExpiresAt:      expiresAt,
			MaxAttempts:    maxAttempts,
		},
	}
	return nil
}

func (m *memSessionRepo) ConsumeKeyAndJoin(_ context.Context, qrTokenHash []byte, customerID string, now time.Time, verifyFn func(rec ActiveKeyRecord) bool) (GuestSessionView, error) {
	var tableID string
	var tInfo struct {
		restID, display string
		qrHash          []byte
		active          bool
	}
	for id, t := range m.tables {
		if security.ConstantTimeEqualHash(t.qrHash, qrTokenHash) && t.active {
			tableID, tInfo = id, t
			break
		}
	}
	if tableID == "" {
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	var sess memSession
	for _, s := range m.sessions {
		if s.tableID == tableID && s.status == SessionStatusActive {
			sess = s
			break
		}
	}
	if sess.id == "" {
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	var activeCount int
	var matchedID string
	for id, k := range m.keys {
		if k.rec.TableSessionID == sess.id && !k.consumed && !k.revoked && now.Before(k.rec.ExpiresAt) && k.rec.FailedAttempts < k.rec.MaxAttempts {
			activeCount++
			if verifyFn(k.rec) {
				matchedID = id
			}
		}
	}
	if activeCount == 0 {
		return GuestSessionView{}, ErrInvalidActivationKey
	}
	if matchedID == "" {
		for id, k := range m.keys {
			if k.rec.TableSessionID == sess.id && !k.consumed && !k.revoked {
				k.rec.FailedAttempts++
				m.keys[id] = k
			}
		}
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	mk := m.keys[matchedID]
	mk.consumed = true
	m.keys[matchedID] = mk

	m.seq++
	mid := fmt.Sprintf("mem-%d", m.seq)
	m.members[mid] = memMember{id: mid, sessionID: sess.id, custID: customerID}
	return GuestSessionView{
		TableSessionID: sess.id,
		RestaurantID:   tInfo.restID,
		RestaurantName: "Bistro",
		Table:          PublicTable{ID: tableID, DisplayName: tInfo.display},
		Status:         SessionStatusActive,
		MembershipID:   mid,
	}, nil
}

func (m *memSessionRepo) GetCurrentGuestSession(_ context.Context, customerID string) (GuestSessionView, error) {
	for _, mem := range m.members {
		if mem.custID == customerID && !mem.revoked {
			s := m.sessions[mem.sessionID]
			if s.status == SessionStatusActive {
				t := m.tables[s.tableID]
				return GuestSessionView{
					TableSessionID: s.id,
					RestaurantID:   s.restaurantID,
					RestaurantName: "Bistro",
					Table:          PublicTable{ID: s.tableID, DisplayName: t.display},
					Status:         s.status,
					MembershipID:   mem.id,
				}, nil
			}
		}
	}
	return GuestSessionView{}, ErrNoActiveSession
}

func (m *memSessionRepo) CloseSession(_ context.Context, restID, sessionID, _ string, _ time.Time) error {
	s, ok := m.sessions[sessionID]
	if !ok || s.restaurantID != restID || s.status != SessionStatusActive {
		return ErrNotFound
	}
	s.status = SessionStatusClosed
	m.sessions[sessionID] = s
	for id, mem := range m.members {
		if mem.sessionID == sessionID {
			mem.revoked = true
			m.members[id] = mem
		}
	}
	for id, k := range m.keys {
		if k.rec.TableSessionID == sessionID && !k.consumed {
			k.revoked = true
			m.keys[id] = k
		}
	}
	return nil
}

func TestTableSessionActivationJoinBindingAndClose(t *testing.T) {
	repo := newMemSessionRepo()
	qr1, qrHash1, _ := security.GenerateOpaqueToken(32)
	qr2, qrHash2, _ := security.GenerateOpaqueToken(32)
	repo.tables["t-1"] = struct {
		restID, display string
		qrHash          []byte
		active          bool
	}{"rest-1", "Table 1", qrHash1, true}
	repo.tables["t-2"] = struct {
		restID, display string
		qrHash          []byte
		active          bool
	}{"rest-1", "Table 2", qrHash2, true}

	auditor := &noopAudit{}
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	svc := NewSessionService(repo, auditor, SessionServiceConfig{
		HMACSecret:  []byte("secret-key-012345678901234567890"),
		KeyTTL:      5 * time.Minute,
		MaxAttempts: 3,
	})
	svc.now = func() time.Time { return now }

	waiter := staff.Principal{StaffUserID: "w-1", RestaurantID: "rest-1", Role: staff.RoleWaiter}
	kitchen := staff.Principal{StaffUserID: "k-1", RestaurantID: "rest-1", Role: staff.RoleKitchen}
	guestA := identity.Principal{CustomerID: "c-1", Name: "Aarav"}
	guestB := identity.Principal{CustomerID: "c-2", Name: "Diya"}

	// Kitchen cannot activate a table.
	if _, err := svc.ActivateTable(context.Background(), kitchen, "t-1", 0, "r0"); err != ErrForbidden {
		t.Fatalf("expected kitchen activate forbidden, got %v", err)
	}

	// Waiter activates Table 1 and gets a key for Guest A.
	actA, err := svc.ActivateTable(context.Background(), waiter, "t-1", 300, "r1")
	if err != nil {
		t.Fatalf("activate table 1 failed: %v", err)
	}

	// Audit log must never contain plaintext activation key.
	auditJSON, _ := json.Marshal(auditor.events)
	if strings.Contains(string(auditJSON), actA.ActivationKey) {
		t.Fatalf("audit event leaked plaintext activation key")
	}

	// Table 1 key cannot join Table 2.
	if _, err := svc.JoinTable(context.Background(), guestA, qr2, actA.ActivationKey, "r2"); err != ErrInvalidActivationKey {
		t.Fatalf("expected cross-table key rejection, got %v", err)
	}

	// Guest A joins Table 1 with valid key.
	viewA, err := svc.JoinTable(context.Background(), guestA, qr1, actA.ActivationKey, "r3")
	if err != nil {
		t.Fatalf("guest A join failed: %v", err)
	}

	// Reusing Guest A's key fails.
	if _, err := svc.JoinTable(context.Background(), guestB, qr1, actA.ActivationKey, "r4"); err != ErrInvalidActivationKey {
		t.Fatalf("expected single-use key reuse rejection, got %v", err)
	}

	// Waiter issues a second key on the SAME active table session for Guest B.
	actB, err := svc.ActivateTable(context.Background(), waiter, "t-1", 300, "r5")
	if err != nil {
		t.Fatalf("second key issue failed: %v", err)
	}
	if actB.TableSessionID != actA.TableSessionID {
		t.Fatalf("expected both keys bound to same active table session")
	}
	viewB, err := svc.JoinTable(context.Background(), guestB, qr1, actB.ActivationKey, "r6")
	if err != nil || viewB.TableSessionID != viewA.TableSessionID {
		t.Fatalf("expected guest B to join same session, got %+v err=%v", viewB, err)
	}

	// Closing session revokes memberships and blocks subsequent access.
	if err := svc.CloseSession(context.Background(), waiter, actA.TableSessionID, "r7"); err != nil {
		t.Fatalf("close session failed: %v", err)
	}
	if _, err := svc.GetCurrentSession(context.Background(), guestA); err != ErrNoActiveSession {
		t.Fatalf("expected no active session after close, got %v", err)
	}
}
