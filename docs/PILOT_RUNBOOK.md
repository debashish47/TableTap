# TableTap Controlled Pilot Runbook

## Pre-Pilot Checklist
- [ ] Real SMS OTP provider adapter deployed and tested end-to-end (`APP_ENV=production`, `OTP_PROVIDER=<provider>`).
- [ ] `OTP_HMAC_SECRET` (>= 32 CSPRNG bytes) and `DATABASE_URL` (`sslmode=verify-full` or `require`) injected via secret manager.
- [ ] `ALLOWED_ORIGINS` restricted to exact `https://` frontend origin(s).
- [ ] Database port is private (never exposed on `0.0.0.0`/public internet).
- [ ] Initial restaurant and `ADMIN` account created via `backend/cmd/bootstrap`.
- [ ] Staff accounts (`WAITER`, `KITCHEN`) created and walked through table activation, order handling, rejection reasons, and table closure.
- [ ] Automated daily encrypted `pg_dump` backups enabled and alerting configured for `5xx`, `/health/ready` failures, OTP delivery failures, and high latency.
- [ ] Manual paper/verbal ordering fallback ready at pilot tables.

## Deployment & Migration Steps
1. Back up the database before applying migrations.
2. Run migrations explicitly (recommended in production instead of `DB_AUTO_MIGRATE=true`):
   ```bash
   ./tabletap-server -migrate-only
   ```
3. Start the new server binary behind HTTPS reverse proxy/ingress.
4. Verify `/health/live` (`200 ok`) and `/health/ready` (`200 ready`).
5. Complete one smoke-test order end-to-end (QR → OTP → key → order → kitchen → served → close table).

## Rollback Procedure
1. Roll back application binary/image to the previous release.
2. If the latest migration must be reverted (confirm no data loss first):
   ```bash
   ./tabletap-server -migrate-down
   ```
3. Re-verify `/health/ready` and critical endpoints.

## Backup & Restore Drill Evidence (2026-12-29)
Executed locally against PostgreSQL 16.16 (`Postgres.app`):
- Dumped `tabletap_test` using `pg_dump -Fc`.
- Restored into fresh database `tabletap_restore_drill` using `pg_restore --no-owner --role=tabletap`.
- Verified identical row counts:
  - `restaurants=2`
  - `staff_users=4`
  - `dining_tables=1`
  - `audit_events=7`
  - `schema_migrations=5`
- Dropped temporary drill database and dump file after verification.

## Operational Signals to Monitor During Pilot
- OTP delivery success rate and provider errors (`OTP_UNAVAILABLE` / `503`).
- Duplicate order rate (target: `0` on retried `Idempotency-Key`).
- Time from `PLACED` to `ACCEPTED` and `READY` to `SERVED`.
- WebSocket disconnect frequency vs polling fallback continuity.
- Table closure conflicts (`409 OUTSTANDING_ORDERS`) indicating stuck kitchen tickets.
