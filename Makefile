# Шпаргалка команд проекта. Запускать из корня: make <команда>.
# На Windows make может не стоять: тогда выполняй команду в скобках из help вручную.

.PHONY: help up down test lint migrate migrate-down run-bot run-worker

help:
	@echo "make up           поднять Postgres, Redis, MinIO, asynqmon  (docker compose up -d)"
	@echo "make down         остановить их, данные останутся в томах   (docker compose down)"
	@echo "make test         тесты с детектором гонок                  (go test -race ./...)"
	@echo "make lint         проверка кода                             (go vet ./...)"
	@echo "make migrate      применить миграцию 0001 к Postgres"
	@echo "make migrate-down откатить миграцию 0001"
	@echo "make run-bot      запустить процесс админ-бота              (go run ./cmd/bot)"
	@echo "make run-worker   запустить процесс воркера задач           (go run ./cmd/worker)"

up:
	docker compose up -d

down:
	docker compose down

test:
	go test -race ./...

lint:
	go vet ./...

migrate:
	docker compose exec -T postgres psql -U bot -d bot -v ON_ERROR_STOP=1 -f /migrations/0001_init.up.sql

migrate-down:
	docker compose exec -T postgres psql -U bot -d bot -v ON_ERROR_STOP=1 -f /migrations/0001_init.down.sql

run-bot:
	go run ./cmd/bot

run-worker:
	go run ./cmd/worker
