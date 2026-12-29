.PHONY: dev-backend dev-frontend fmt fmt-check lint test build migrate-up migrate-down

dev-backend:
	cd backend && go run ./cmd/server

dev-frontend:
	cd frontend && npm run dev

fmt:
	cd backend && gofmt -w .
	cd frontend && npm run fmt

fmt-check:
	cd backend && test -z "$$(gofmt -l .)"
	cd frontend && npm run fmt:check

lint:
	cd backend && go vet ./...
	cd frontend && npm run lint && npm run typecheck

test:
	cd backend && go test -race ./...
	cd frontend && npm test

build:
	cd backend && go build -o bin/tabletap-server ./cmd/server
	cd frontend && npm run build

migrate-up:
	cd backend && go run ./cmd/server -migrate-only

migrate-down:
	cd backend && go run ./cmd/server -migrate-down
