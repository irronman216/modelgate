.PHONY: up down logs run run-ingestor build test tidy

up:
	docker-compose up -d

down:
	docker-compose down

logs:
	docker-compose logs -f

run:
	go run ./cmd/gateway

run-ingestor:
	go run ./cmd/ingestor

build:
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/keyctl ./cmd/keyctl
	go build -o bin/ingestor ./cmd/ingestor

test:
	go test -v ./...

tidy:
	go mod tidy
