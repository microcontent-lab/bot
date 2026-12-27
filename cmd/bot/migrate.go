package main

// ФАЙЛ: cmd/bot/migrate.go
// СЛОЙ: точка входа процесса bot. ЗАДАЧА: шаг 9 (feat/storage).
// ОТВЕТСТВЕННОСТЬ: команда «bot migrate up|down [сколько]» — применить или откатить миграции базы.
// НЕЛЬЗЯ: писать здесь бизнес-логику; правила миграций живут в storage/postgres.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/config"
	"github.com/microcontent-lab/bot/internal/pkg/logx"
	"github.com/microcontent-lab/bot/internal/storage/postgres"
)

// migrateTimeout — предел всей работы с миграциями.
const migrateTimeout = time.Minute

// runMigrate выполняет «up» (применить новое) или «down [сколько]» (откатить с конца; без числа — одну).
func runMigrate(args []string) error {
	if len(args) == 0 {
		return errors.New("использование: bot migrate up | down [сколько]")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logx.New(cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), migrateTimeout)
	defer cancel()
	pool, err := postgres.NewPool(ctx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch args[0] {
	case "up":
		done, err := postgres.MigrateUp(ctx, pool)
		if err != nil {
			return err
		}
		log.Info("миграции применены", zap.Strings("versions", done))
		return nil
	case "down":
		n := 1
		if len(args) == 2 {
			if n, err = strconv.Atoi(args[1]); err != nil || n < 1 {
				return fmt.Errorf("сколько откатывать — целое число от 1, получено %q", args[1])
			}
		}
		done, err := postgres.MigrateDown(ctx, pool, n)
		if err != nil {
			return err
		}
		log.Info("миграции откатены", zap.Strings("versions", done))
		return nil
	}
	return errors.New("использование: bot migrate up | down [сколько]")
}
