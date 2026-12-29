package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
)

const (
	ActorStaff    = "STAFF"
	ActorCustomer = "CUSTOMER"
	ActorSystem   = "SYSTEM"

	OutcomeSuccess = "SUCCESS"
	OutcomeFailure = "FAILURE"
)

// Event describes an append-only audit entry.
// Never place secrets, passwords, OTPs, activation keys, raw tokens, full DOBs,
// or full phone numbers in Metadata.
type Event struct {
	RestaurantID *string
	ActorType    string
	ActorID      *string
	Action       string
	TargetType   *string
	TargetID     *string
	RequestID    string
	Outcome      string
	Metadata     map[string]any
}

// Recorder persists audit events.
type Recorder interface {
	Record(ctx context.Context, event Event)
}

// PostgresRecorder writes audit events to PostgreSQL using parameterized SQL.
type PostgresRecorder struct {
	db  *sql.DB
	log *slog.Logger
}

// NewPostgresRecorder constructs a PostgresRecorder.
func NewPostgresRecorder(db *sql.DB, log *slog.Logger) *PostgresRecorder {
	return &PostgresRecorder{db: db, log: log}
}

// Record stores event in audit_events; storage errors are logged safely without leaking payloads.
func (r *PostgresRecorder) Record(ctx context.Context, event Event) {
	if r == nil || r.db == nil || event.Action == "" {
		return
	}

	meta := event.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		if r.log != nil {
			r.log.Warn("failed to marshal audit metadata", slog.String("action", event.Action))
		}
		metaJSON = []byte("{}")
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO audit_events (
			restaurant_id, actor_type, actor_id, action, target_type, target_id, request_id, outcome, metadata
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`,
		nullableString(event.RestaurantID),
		event.ActorType,
		nullableString(event.ActorID),
		event.Action,
		nullableString(event.TargetType),
		nullableString(event.TargetID),
		nullIfEmpty(event.RequestID),
		event.Outcome,
		metaJSON,
	)
	if err != nil && r.log != nil {
		r.log.Warn("failed to persist audit event",
			slog.String("action", event.Action),
			slog.String("request_id", event.RequestID),
			slog.String("error", err.Error()),
		)
	}
}

func nullableString(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
