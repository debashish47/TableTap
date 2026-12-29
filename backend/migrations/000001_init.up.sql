-- Baseline migration for TableTap.
-- Ensures cryptographic helpers are available; business tables begin in Phase 1.
CREATE EXTENSION IF NOT EXISTS pgcrypto;
