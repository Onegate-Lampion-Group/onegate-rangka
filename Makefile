-include .env
export

.PHONY: up down migrate migrate-down seed gen-api dev-api dev-web test test-api test-web build

up:
	docker compose -f deploy/docker-compose.yml up -d

down:
	docker compose -f deploy/docker-compose.yml down

migrate:
	migrate -path apps/api/migrations -database "$${DATABASE_URL}" up

migrate-down:
	migrate -path apps/api/migrations -database "$${DATABASE_URL}" down 1

seed:
	cd apps/api && go run ./cmd/server seed

gen-api:
	cd packages/contracts && pnpm run generate

dev-api:
	cd apps/api && go run ./cmd/server

dev-web:
	cd apps/web && pnpm dev

test-api:
	cd apps/api && go test -v ./...

test-web:
	cd apps/web && pnpm test

test: test-api test-web

build:
	cd apps/web && pnpm build
	cd apps/api && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o ../../bin/server ./cmd/server
