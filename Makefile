-include .env
export

APP_NAME=hokben-api
MIGRATE=go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

DB_HOST ?= localhost
DB_PORT ?= 5432
DB_USER ?= hokben
DB_PASSWORD ?= hokben_secret_change_me
DB_NAME ?= hokben_tx_db
DB_SSLMODE ?= disable

DB_DSN ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=$(DB_SSLMODE)

.PHONY: build run test test-race lint migrate-up migrate-down

build:
	go build -o bin/$(APP_NAME) ./cmd/api

run:
	go run ./cmd/api

seed:
	go run ./cmd/api --seed-only

test:
	go test ./... -v

test-race:
	go test -race ./...

lint:
	golangci-lint run ./...

migrate-up:
	$(MIGRATE) -path migrations -database "$(DB_DSN)" up

migrate-down:
	$(MIGRATE) -path migrations -database "$(DB_DSN)" down 1
