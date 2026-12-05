MIGRATIONS_DIR = migrations
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: build run migrate seed migrate-create sqlc test lint

build:
	go build $(LDFLAGS) -o bin/ ./cmd/...

run:
	go run $(LDFLAGS) ./cmd/api

migrate:
	go run $(LDFLAGS) ./cmd/migrator

seed:
	go run $(LDFLAGS) ./cmd/seed

sqlc:
	sqlc generate -f internal/repository/postgres/sqlc.yaml

migrate-create:
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

test:
	go test ./...

lint:
	golangci-lint run ./...
