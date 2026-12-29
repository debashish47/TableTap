# TableTap

QR-based restaurant ordering and table management system (single-restaurant MVP with multi-tenant data model).

See [docs/PRD.md](docs/PRD.md) for full product requirements, architecture, security gates, and the incremental implementation roadmap. See [AGENTS.md](AGENTS.md) for repository conventions.

## Current Status

**Phase 0 — Project foundation** (scaffolded; local toolchain verification pending).

Implemented in this phase:
- Repository layout (`backend/`, `frontend/`, `docs/`, `.github/workflows/`)
- Go modular-monolith HTTP server (`net/http`, Go 1.22+) with `/health/live` and `/health/ready`
- Fail-safe environment configuration validation
- Structured JSON logging (`log/slog`) with request IDs, panic recovery, body-size limits, security headers, CORS allowlist, generic error envelopes, and graceful shutdown
- PostgreSQL connection pooling (`pgx/v5`) and embedded SQL migration runner with advisory locking (`backend/migrations/`)
- React + TypeScript + Tailwind CSS mobile-first shell with a backend health check screen
- Local Docker Compose setup (PostgreSQL + backend + frontend, DB bound to `127.0.0.1` only)
- GitHub Actions CI workflow (formatting, linting/vet, tests, build)

## Repository Structure

```text
TableTap/
├── .github/workflows/ci.yml   # PR checks (backend + frontend)
├── backend/
│   ├── cmd/server/            # Application entrypoint
│   ├── internal/platform/     # Config, logger, database, migrate, httpx, health
│   ├── migrations/            # Embedded SQL migrations (up/down)
│   ├── Dockerfile
│   └── go.mod
├── frontend/
│   ├── src/                   # React + TS + Tailwind mobile-first shell
│   ├── Dockerfile
│   └── package.json
├── docs/PRD.md                # Full Product Requirements Document
├── AGENTS.md                  # AI assistant & repo security guidelines
├── docker-compose.yml         # Local development stack
├── Makefile                   # Common dev, lint, and test commands
└── .env.example               # Safe environment variable placeholders
```

## Prerequisites

- Go `1.23+` (1.22+ minimum)
- Node.js `20+` and npm `10+`
- PostgreSQL `16+` (or Docker with Compose v2)

## Local Setup

1. Copy environment variables:
   ```bash
   cp .env.example .env
   ```

2. Initialize dependency lockfiles (first time after installing Go/Node):
   ```bash
   cd backend && go mod tidy && cd ..
   cd frontend && npm install && cd ..
   ```

3. Start PostgreSQL (via Docker Compose):
   ```bash
   docker compose up -d postgres
   ```

4. Run the backend (runs pending migrations automatically when `DB_AUTO_MIGRATE=true`):
   ```bash
   make dev-backend
   ```

5. Run the frontend (in a separate terminal):
   ```bash
   make dev-frontend
   ```

6. Verify:
   - Frontend: `http://localhost:5173`
   - Backend liveness: `http://127.0.0.1:8080/health/live`
   - Backend readiness: `http://127.0.0.1:8080/health/ready`

Or start the whole stack with Docker Compose:
```bash
docker compose up --build
```

## Common Commands

```bash
make fmt       # Format Go and frontend code
make lint      # Run go vet, ESLint, and TypeScript typecheck
make test      # Run backend and frontend unit tests
make build     # Build backend binary and frontend bundle
```

## Health Endpoints

- `GET /health/live` — returns `{"data":{"status":"ok"}}` when the process is running.
- `GET /health/ready` — pings PostgreSQL with a short timeout and returns `200` (`ready`) or `503` (`unavailable`). Neither endpoint exposes configuration, credentials, or infrastructure details.

## Next Phase

**Phase 1 — Restaurant, staff and table management**: initial restaurant bootstrap seed, staff authentication (Argon2id/bcrypt + secure HttpOnly cookie sessions + CSRF), RBAC (`ADMIN`, `WAITER`, `KITCHEN`), restaurant-scoped table CRUD, and opaque QR token generation + public lookup.
