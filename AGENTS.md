# Repository Instructions for AI Assistants (TableTap)

Read [docs/PRD.md](docs/PRD.md) and inspect the relevant existing code before making changes.

## Architecture & Scope
- Preserve the existing **modular monolith** architecture unless a change is explicitly approved.
- Use **Go** (`net/http` + `log/slog` + PostgreSQL) for backend code and **React + TypeScript + Tailwind CSS** for frontend code.
- Keep domain boundaries clean under `backend/internal/` (identity, restaurant, table, menu, order, staff, kitchen, realtime, promotion, notification).
- Use PostgreSQL SQL migrations under `backend/migrations/` for every schema change. Never rely on manual DB edits.
- Do not introduce microservices, Kafka, Kubernetes, Redis (until required by a later phase), or unnecessary dependencies without explaining why and obtaining approval.
- Work incrementally, one phase/task at a time. Do not implement future phases or refactor unrelated files without approval.

## Security & Privacy Guardrails
- Keep business rules, authorization, and validation in backend/domain services — never only in UI components.
- Every tenant-owned database query must be scoped to the authenticated restaurant context.
- Never trust `restaurant_id`, `role`, `price`, `order_total`, `customer_id`, or `status` supplied by the client without server-side authorization and validation.
- Use parameterized SQL exclusively. Never concatenate user input into SQL strings.
- Store money as integer minor units (`BIGINT`, e.g., paise for INR). Never use floating-point types for money.
- Use `crypto/rand` for OTPs, activation keys, QR tokens, and session tokens. Store only hashes/verifiers — never plaintext secrets.
- Do not store secrets, OTPs, activation keys, raw session tokens, `Authorization` headers, cookies, full DOB, or full phone numbers in source control or logs.
- Do not store customer or staff session tokens in `localStorage`.
- Production cookies must use `HttpOnly`, `Secure`, and an appropriate `SameSite` policy, with CSRF protection for cookie-authenticated mutations.
- Never expose database ports publicly in deployment configurations.
- Validate configuration at startup and fail closed in production if required settings are missing.
- Never silently weaken a security check to make a test pass.
- Do not create fake production data or bypass authentication in production builds.

## Quality & Testing
- Every new API endpoint must include request validation, authorization, generic external error responses, and tests (success, validation failure, unauthorized access, and edge cases).
- Every bug fix must include a regression test where practical.
- Never claim tests, linters, or builds passed unless you actually ran them.
- If the PRD is ambiguous, state the ambiguity and propose the smallest safe assumption instead of inventing behavior.
- Report changed files, migration steps, test commands/results, security checks, and remaining limitations after each task.
