-- Phase 2 schema: customer identity, OTP challenges, customer sessions, marketing consent ledger,
-- table sessions, activation keys, and table session memberships.
-- Raw OTPs, raw activation keys, and raw session/CSRF tokens are never stored.

CREATE TABLE customers (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name              VARCHAR(120) NOT NULL,
    phone_e164        VARCHAR(16) NOT NULL UNIQUE,
    phone_verified_at TIMESTAMPTZ,
    date_of_birth     DATE NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);

CREATE TABLE otp_challenges (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_e164         VARCHAR(16) NOT NULL,
    purpose            VARCHAR(20) NOT NULL,
    verifier_hash      BYTEA NOT NULL,
    expires_at         TIMESTAMPTZ NOT NULL,
    attempts           SMALLINT NOT NULL DEFAULT 0,
    max_attempts       SMALLINT NOT NULL DEFAULT 5,
    consumed_at        TIMESTAMPTZ,
    superseded_at      TIMESTAMPTZ,
    pending_name       VARCHAR(120),
    pending_dob        DATE,
    provider_reference VARCHAR(150),
    delivery_status    VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT otp_challenges_purpose_check CHECK (purpose IN ('REGISTER', 'LOGIN', 'PHONE_CHANGE')),
    CONSTRAINT otp_challenges_attempts_check CHECK (attempts >= 0 AND max_attempts > 0)
);

CREATE INDEX idx_otp_challenges_phone_created_at ON otp_challenges (phone_e164, created_at DESC);
CREATE INDEX idx_otp_challenges_expires_at ON otp_challenges (expires_at);

CREATE TABLE customer_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    token_hash      BYTEA NOT NULL UNIQUE,
    csrf_token_hash BYTEA NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_customer_sessions_customer_id ON customer_sessions (customer_id);
CREATE INDEX idx_customer_sessions_expires_at ON customer_sessions (expires_at);

CREATE TABLE customer_consents (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id           UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    restaurant_id         UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    purpose               VARCHAR(40) NOT NULL,
    channel               VARCHAR(20) NOT NULL,
    status                VARCHAR(10) NOT NULL,
    consent_text_version  VARCHAR(50) NOT NULL,
    consent_text_snapshot TEXT NOT NULL,
    source                VARCHAR(30) NOT NULL,
    captured_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    withdrawn_at          TIMESTAMPTZ,
    CONSTRAINT customer_consents_channel_check CHECK (channel IN ('SMS', 'WHATSAPP', 'EMAIL')),
    CONSTRAINT customer_consents_status_check CHECK (status IN ('GRANTED', 'WITHDRAWN')),
    CONSTRAINT customer_consents_source_check CHECK (source IN ('REGISTRATION', 'PROFILE', 'OPT_OUT'))
);

CREATE INDEX idx_customer_consents_lookup
    ON customer_consents (customer_id, restaurant_id, purpose, channel, captured_at DESC);

CREATE TABLE table_sessions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id         UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    table_id              UUID NOT NULL REFERENCES dining_tables(id) ON DELETE RESTRICT,
    status                VARCHAR(20) NOT NULL,
    activated_by_staff_id UUID NOT NULL REFERENCES staff_users(id) ON DELETE RESTRICT,
    started_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at             TIMESTAMPTZ,
    closed_by_staff_id    UUID REFERENCES staff_users(id) ON DELETE RESTRICT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT table_sessions_status_check CHECK (status IN ('ACTIVE', 'CLOSED'))
);

CREATE UNIQUE INDEX one_active_session_per_table
    ON table_sessions (table_id)
    WHERE status = 'ACTIVE';

CREATE INDEX idx_table_sessions_restaurant_status ON table_sessions (restaurant_id, status);

CREATE TABLE table_activation_keys (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    table_session_id    UUID NOT NULL REFERENCES table_sessions(id) ON DELETE CASCADE,
    key_hash            BYTEA NOT NULL,
    expires_at          TIMESTAMPTZ NOT NULL,
    consumed_at         TIMESTAMPTZ,
    revoked_at          TIMESTAMPTZ,
    failed_attempts     SMALLINT NOT NULL DEFAULT 0,
    max_attempts        SMALLINT NOT NULL DEFAULT 5,
    created_by_staff_id UUID NOT NULL REFERENCES staff_users(id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT table_activation_keys_attempts_check CHECK (failed_attempts >= 0 AND max_attempts > 0)
);

CREATE INDEX idx_table_activation_keys_session_id ON table_activation_keys (table_session_id);

CREATE TABLE table_session_members (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    table_session_id UUID NOT NULL REFERENCES table_sessions(id) ON DELETE CASCADE,
    customer_id      UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    joined_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at       TIMESTAMPTZ
);

CREATE UNIQUE INDEX one_active_membership_per_customer_session
    ON table_session_members (table_session_id, customer_id)
    WHERE revoked_at IS NULL;

CREATE INDEX idx_table_session_members_customer_id ON table_session_members (customer_id);
