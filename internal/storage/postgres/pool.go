package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 9 (feat/storage).
// ОТВЕТСТВЕННОСТЬ: pgxpool — создание пула, ping, закрытие.
// МОЖНО ИМПОРТИРОВАТЬ: context, fmt, time, pgxpool.
// НЕЛЬЗЯ: импортировать usecase и domain-бизнес-правила.
// ГОТОВО, КОГДА: пул поднимается и корректно закрывается.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pingTimeout — сколько ждём ответа базы при старте.
const pingTimeout = 5 * time.Second

// NewPool открывает пул соединений и убеждается, что база отвечает; иначе возвращает ошибку.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("не могу настроить подключение к базе: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("база не отвечает: %w", err)
	}
	return pool, nil
}
