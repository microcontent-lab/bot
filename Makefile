# Шпаргалка команд проекта. Запускать из корня: make <команда>.
# На Windows make может не стоять: тогда выполняй команду в скобках из help вручную.

.PHONY: help up down logs test test-storage lint migrate migrate-down run-bot run-worker

help:
	@echo "make up           поднять Postgres, Redis, MinIO, asynqmon  (docker compose up -d --wait)"
	@echo "make down         остановить их, данные останутся в томах   (docker compose down)"
	@echo "make logs         логи инфраструктуры                       (docker compose logs -f --tail=100)"
	@echo "make test         тесты с детектором гонок                  (go test -race ./...)"
	@echo "make test-storage тесты хранилища на настоящем Postgres    (сначала make up)"
	@echo "make lint         проверка кода                             (go vet ./... && golangci-lint run)"
	@echo "make migrate      применить миграции базы                   (go run ./cmd/bot migrate up)"
	@echo "make migrate-down откатить последнюю миграцию              (go run ./cmd/bot migrate down)"
	@echo "make run-bot      запустить процесс админ-бота              (go run ./cmd/bot)"
	@echo "make run-worker   запустить процесс воркера задач           (go run ./cmd/worker)"
	@echo "make test-queue   тесты очереди на настоящем Redis          (сначала make up)"
	@echo "make test-blob    тесты склада файлов на настоящем MinIO     (сначала make up)"

up:
	docker compose up -d --wait

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

test:
	go test -race ./...

# Тесты хранилища на настоящем Postgres из compose. Данные разработки не трогаются:
# тесты пересоздают свою схему bot_test. Без переменной эти тесты просто пропускаются.
test-storage: export TEST_DATABASE_DSN = postgres://bot:bot@localhost:5432/bot?sslmode=disable
test-storage:
	go test -race ./internal/storage/postgres/

lint:
	go vet ./...
	golangci-lint run

# Миграции применяет сама программа: файлы вшиты в неё, а таблица schema_migrations
# помнит, что уже применено. Откатить больше одной: go run ./cmd/bot migrate down 2
migrate:
	go run ./cmd/bot migrate up

migrate-down:
	go run ./cmd/bot migrate down

run-bot:
	go run ./cmd/bot

run-worker:
	go run ./cmd/worker

# Тесты очереди на настоящем Redis из compose. Каждый запуск слушает свою очередь,
# рабочую очередь не трогает. Без переменной эти тесты просто пропускаются.
.PHONY: test-queue
test-queue: export TEST_REDIS_ADDR = localhost:633
test-queue:
	go test -race ./internal/adapter/queue/asynq/

# Тесты склада файлов на настоящем MinIO из compose. Корзина своя (bot-test),
# данные разработки не трогаются. Без переменной эти тесты просто пропускаются.
.PHONY: test-blob
test-blob: export TEST_MINIO_ENDPOINT = localhost:9000
test-blob: export TEST_MINIO_ACCESS_KEY = minioadmin
test-blob: export TEST_MINIO_SECRET_KEY = minioadmin
test-blob:
	go test -race ./internal/storage/minio/
