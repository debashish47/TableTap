-- Phase 1 core schema: restaurants, staff users/sessions, dining tables, and append-only audit log.
-- Money values are stored as BIGINT minor units in later menu/order phases.
-- Raw passwords, session tokens, CSRF tokens, and QR tokens are never stored.

CREATE TABLE restaurants (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       VARCHAR(150) NOT NULL,
    slug       VARCHAR(100) NOT NULL UNIQUE,
    phone      VARCHAR(30),
    address    TEXT,
    currency   CHAR(3) NOT NULL DEFAULT 'INR',
    timezone   VARCHAR(60) NOT NULL DEFAULT 'Asia/Kolkata',
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT restaurants_slug_format CHECK (slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$')
);

CREATE TABLE staff_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    name          VARCHAR(120) NOT NULL,
    phone_e164    VARCHAR(16) NOT NULL,
    role          VARCHAR(20) NOT NULL,
    password_hash TEXT NOT NULL,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT staff_users_role_check CHECK (role IN ('ADMIN', 'WAITER', 'KITCHEN')),
    CONSTRAINT staff_users_restaurant_phone_unique UNIQUE (restaurant_id, phone_e164)
);

CREATE INDEX idx_staff_users_restaurant_id ON staff_users (restaurant_id);

CREATE TABLE staff_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    staff_user_id   UUID NOT NULL REFERENCES staff_users(id) ON DELETE CASCADE,
    restaurant_id   UUID NOT NULL REFERENCES restaurants(id) ON DELETE CASCADE,
    token_hash      BYTEA NOT NULL UNIQUE,
    csrf_token_hash BYTEA NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_staff_sessions_staff_user_id ON staff_sessions (staff_user_id);
CREATE INDEX idx_staff_sessions_expires_at ON staff_sessions (expires_at);

CREATE TABLE dining_tables (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    table_number  VARCHAR(30) NOT NULL,
    display_name  VARCHAR(60),
    qr_token_hash BYTEA NOT NULL UNIQUE,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT dining_tables_restaurant_number_unique UNIQUE (restaurant_id, table_number)
);

CREATE INDEX idx_dining_tables_restaurant_id ON dining_tables (restaurant_id);

CREATE TABLE audit_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID REFERENCES restaurants(id) ON DELETE SET NULL,
    actor_type    VARCHAR(20) NOT NULL,
    actor_id      UUID,
    action        VARCHAR(80) NOT NULL,
    target_type   VARCHAR(40),
    target_id     UUID,
    request_id    VARCHAR(64),
    outcome       VARCHAR(20) NOT NULL,
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT audit_events_actor_type_check CHECK (actor_type IN ('STAFF', 'CUSTOMER', 'SYSTEM')),
    CONSTRAINT audit_events_outcome_check CHECK (outcome IN ('SUCCESS', 'FAILURE'))
);

CREATE INDEX idx_audit_events_restaurant_created_at ON audit_events (restaurant_id, created_at DESC);
