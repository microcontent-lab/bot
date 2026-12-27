package main

// ФАЙЛ: cmd/bot/bot.go
// СЛОЙ: точка входа процесса bot. ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: собрать зависимости процесса bot и запустить админ-бота Telegram.
// НЕЛЬЗЯ: писать здесь бизнес-логику — она живёт в internal/usecase.

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	queue "github.com/microcontent-lab/bot/internal/adapter/queue/asynq"
	"github.com/microcontent-lab/bot/internal/config"
	"github.com/microcontent-lab/bot/internal/delivery/telegram"
	"github.com/microcontent-lab/bot/internal/pkg/logx"
	"github.com/microcontent-lab/bot/internal/storage/postgres"
	"github.com/microcontent-lab/bot/internal/usecase"
)

// runBot собирает зависимости и работает, пока не остановят (Ctrl+C или сигнал завершения).
func runBot() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logx.New(cfg.LogLevel)

	// Сигнал остановки отменяет контекст: бот доопрашивает Bot API и аккуратно закрывается.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	redis := queue.NewClient(cfg.RedisAddr)
	defer func() { _ = redis.Close() }()

	uc := usecase.New(usecase.Deps{
		Items: postgres.NewItems(pool),
		Tasks: queue.NewEnqueuer(redis, queue.DefaultQueue),
	})
	bot, err := telegram.NewBot(cfg.Telegram.Token, cfg.Telegram.ProxyURL, log)
	if err != nil {
		return err
	}
	router := &telegram.Router{
		Add: &telegram.AddHandler{Uc: uc, Admin: cfg.Telegram.AdminID, Send: bot.SendMessage, Log: log},
		Log: log,
	}
	if cfg.Telegram.AdminID == 0 {
		log.Warn("TELEGRAM_ADMIN_ID не задан: бот никого не считает админом. " +
			"Напиши боту любое сообщение — он ответит твоим ID")
	}

	log.Info("админ-бот запущен")
	return bot.Run(ctx, router.Handle)
}
