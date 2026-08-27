.PHONY: build run test lint migrate-up migrate-down docker-up docker-down

BIN=./bin/dps
MAIN=./cmd/api/main.go

build:
	go build -o $(BIN) $(MAIN)

run:
	go run $(MAIN)

test:
	go test ./... -v -race

test-unit:
	go test ./internal/... -v -race

test-integration:
	go test ./tests/... -v -race -timeout 120s

lint:
	golangci-lint run ./...

migrate-up:
	goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir migrations postgres "$(DATABASE_URL)" down

docker-up:
	docker compose up --build

docker-down:
	docker compose down -v

tidy:
	go mod tidy
	go mod vendor
