# TableTap Security Matrix (Phase 7)

## Endpoint-to-Role Authorization Matrix

| Method & Path | Auth | Role(s) | CSRF | Tenant / Ownership Scope |
|---|---|---|---|---|
| `GET /health/live` | Public | — | — | None (no secrets/env exposed) |
| `GET /health/ready` | Public | — | — | None (pings DB; generic 503 on error) |
| `GET /api/v1/public/qr/{qr_token}` | Public | — | — | SHA-256 hash lookup; active table + active restaurant only |
| `POST /api/v1/staff/auth/login` | Public | — | — | Rate-limited; generic `INVALID_CREDENTIALS` |
| `POST /api/v1/staff/auth/logout` | Staff cookie | Any staff | Required | Revokes caller's own session |
| `GET /api/v1/staff/auth/me` | Staff cookie | Any staff | — | Caller's own session identity |
| `GET /api/v1/admin/staff` | Staff cookie | `ADMIN` | — | `WHERE restaurant_id = principal.RestaurantID`; masked phones |
| `POST /api/v1/admin/staff` | Staff cookie | `ADMIN` | Required | Forces `principal.RestaurantID`; rejects unknown JSON fields |
| `GET /api/v1/staff/tables` | Staff cookie | `ADMIN`, `WAITER`, `KITCHEN` | — | `WHERE restaurant_id = principal.RestaurantID` |
| `POST /api/v1/staff/tables` | Staff cookie | `ADMIN` | Required | Forces `principal.RestaurantID`; returns raw QR once |
| `PATCH /api/v1/staff/tables/{id}` | Staff cookie | `ADMIN` | Required | `WHERE id = $1 AND restaurant_id = $2` |
| `POST /api/v1/staff/tables/{id}/qr/regenerate` | Staff cookie | `ADMIN` | Required | Replaces `qr_token_hash`; old QR invalidated immediately |
| `POST /api/v1/staff/tables/{id}/activate` | Staff cookie | `WAITER`, `ADMIN` | Required | Table ownership check; key HMAC-bound to restaurant/table/session |
| `POST /api/v1/staff/table-sessions/{session_id}/close` | Staff cookie | `WAITER`, `ADMIN` | Required | Blocks close (`409`) if active orders remain |
| `GET /api/v1/admin/menu/categories` | Staff cookie | `ADMIN` | — | `WHERE restaurant_id = principal.RestaurantID` |
| `POST /api/v1/admin/menu/categories` | Staff cookie | `ADMIN` | Required | Forces `principal.RestaurantID` |
| `PATCH /api/v1/admin/menu/categories/{id}` | Staff cookie | `ADMIN` | Required | `WHERE id = $1 AND restaurant_id = $2` |
| `GET /api/v1/admin/menu/items` | Staff cookie | `ADMIN` | — | `WHERE restaurant_id = principal.RestaurantID` |
| `POST /api/v1/admin/menu/items` | Staff cookie | `ADMIN` | Required | Verifies category belongs to caller's restaurant |
| `PATCH /api/v1/admin/menu/items/{id}` | Staff cookie | `ADMIN` | Required | `WHERE id = $1 AND restaurant_id = $2` |
| `PATCH /api/v1/admin/menu/items/{id}/availability` | Staff cookie | `ADMIN` | Required | `WHERE id = $1 AND restaurant_id = $2` |
| `POST /api/v1/admin/menu/items/{id}/customization-groups` | Staff cookie | `ADMIN` | Required | Verifies item belongs to caller's restaurant |
| `POST /api/v1/admin/customization-groups/{id}/options` | Staff cookie | `ADMIN` | Required | Verifies group belongs to caller's restaurant |
| `GET /api/v1/staff/orders` | Staff cookie | `ADMIN`, `WAITER`, `KITCHEN` | — | `WHERE restaurant_id = principal.RestaurantID`; omits DOB & phone |
| `PATCH /api/v1/staff/orders/{id}/status` | Staff cookie | Role matrix | Required | `KITCHEN`/`ADMIN` for accept/reject/prep/ready; `WAITER`/`ADMIN` for served |
| `PATCH /api/v1/staff/orders/{id}/served` | Staff cookie | `WAITER`, `ADMIN` | Required | `READY → SERVED` only |
| `GET /api/v1/staff/ws` | Staff cookie | Any staff | Origin allowlist | Subscribes strictly to `restaurant:<principal.RestaurantID>` |
| `POST /api/v1/auth/register` | Public | — | — | Rate-limited; never overwrites verified customer before OTP |
| `POST /api/v1/auth/send-otp` | Public | — | — | Rate-limited; cooldown enforced; generic response |
| `POST /api/v1/auth/verify-otp` | Public | — | — | Rate-limited; HMAC verifier; single-use atomic consume |
| `POST /api/v1/auth/logout` | Customer cookie | Customer | Required | Revokes caller's own session |
| `GET /api/v1/customers/me` | Customer cookie | Customer | — | Caller's own profile (masked phone, no DOB) |
| `PATCH /api/v1/customers/me` | Customer cookie | Customer | Required | Updates display name only |
| `POST /api/v1/table-sessions/activate` | Customer cookie | Customer | Required | Rate-limited; atomic single-use key bound to QR table |
| `GET /api/v1/table-sessions/current` | Customer cookie | Customer | — | Caller's own active membership |
| `GET /api/v1/restaurants/{restaurant_id}/menu` | Customer cookie | Customer | — | Must match caller's active table session restaurant |
| `GET /api/v1/menu/items/{item_id}` | Customer cookie | Customer | — | Must belong to caller's active table session restaurant |
| `POST /api/v1/orders` | Customer cookie | Customer | Required | Mandatory `Idempotency-Key`; server pricing; rejects unknown fields |
| `GET /api/v1/orders/{order_id}` | Customer cookie | Customer | — | Ordering customer only (`404` otherwise) |
| `GET /api/v1/customers/me/orders` | Customer cookie | Customer | — | Ordering customer only |
| `GET /api/v1/customer/ws` | Customer cookie | Customer | Origin allowlist | Subscribes strictly to `customer:<principal.CustomerID>` |

## Verified Controls
- Tested via `backend/internal/security_matrix_test.go` (`TestHTTPSecurityMatrixAndCrossTenantIDOR`) and `backend/internal/integration_test.go` (`TestPostgresEndToEndPhases1And2`) against live PostgreSQL 16.
- Cookies: `HttpOnly`, `SameSite=Lax`, `Secure` enforced when `APP_ENV=production`.
- Separate CSRF cookies for staff (`tabletap_csrf`) and customers (`tabletap_customer_csrf`), verified in constant time against SHA-256 session-bound hashes.
- Passwords hashed with Argon2id; OTPs and activation keys stored as domain-bound HMAC-SHA256 verifiers; session and QR tokens stored as SHA-256 hashes.
- Security headers: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`, `Permissions-Policy`, and `HSTS` in production.

## Pre-Production Release Blockers (Must Complete Before Live Pilot)
- [ ] Replace `OTP_PROVIDER=local` with an approved SMS provider adapter (e.g., MSG91). `config.Validate()` already fails closed in production if `local`/`dev` is set.
- [ ] Configure TLS termination (reverse proxy / managed ingress) and set `ALLOWED_ORIGINS` to exact `https://` pilot origin(s).
- [ ] Configure PostgreSQL TLS (`sslmode=require` or `verify-full`) and secret management for `DATABASE_URL` and `OTP_HMAC_SECRET`.
- [ ] Set up centralized error monitoring/alerting and automated encrypted daily database backups.
- [ ] Complete real-device mobile QA on current Android Chrome and iOS Safari browsers.
