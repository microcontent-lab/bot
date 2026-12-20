# Шпаргалка команд проекта. Запускать из корня: make <команда>.
# На Windows make может не стоять: тогда выполняй команду в скобках из help вручную.
# Пояснения в help латиницей: make на Windows читает файл как CP1251 и портит кириллицу.

.PHONY: help up down logs test lint migrate migrate-down run-bot run-worker

help:
	@echo "make up           start Postgres, Redis, MinIO, asynqmon  (docker compose up -d --wait)"
	@echo "make down         stop them, data stays in volumes        (docker compose down)"
	@echo "make logs         follow infrastructure logs              (docker compose logs -f --tail=100)"
	@echo "make test         tests with race detector                (go test -race ./...)"
	@echo "make lint         code checks                             (go vet ./... && golangci-lint run)"
	@echo "make migrate      apply migration 0001 to Postgres"
	@echo "make migrate-down roll back migration 0001"
	@echo "make run-bot      run the admin bot process               (go run ./cmd/bot)"
	@echo "make run-worker   run the task worker process             (go run ./cmd/worker)"

up:
	docker compose up -d --wait

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

# Миграция подаётся на вход psql потоком, а не путём: /migrations/... Git Bash
# превращает в D:/Git/..., и psql внутри контейнера такой файл не находит.
migrate:
	docker compose exec -T postgres psql -U bot -d bot -v ON_ERROR_STOP=1 < migrations/0001_init.up.sql

migrate-down:
	docker compose exec -T postgres psql -U bot -d bot -v ON_ERROR_STOP=1 < migrations/0001_init.down.sql

run-bot:
	go run ./cmd/bot

run-worker:
	go run ./cmd/worker
