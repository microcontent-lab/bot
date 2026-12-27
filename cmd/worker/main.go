package main

// ФАЙЛ: cmd/worker/main.go
// СЛОЙ: точка входа процесса worker. ЗАДАЧА: шаг 12 (feat/fetch).
// ОТВЕТСТВЕННОСТЬ: собрать зависимости и запустить потребителя задач Asynq.
// НЕЛЬЗЯ: писать здесь бизнес-логику — она живёт в internal/usecase.

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/adapter/ai"
	"github.com/microcontent-lab/bot/internal/adapter/fetcher"
	queue "github.com/microcontent-lab/bot/internal/adapter/queue/asynq"
	"github.com/microcontent-lab/bot/internal/config"
	"github.com/microcontent-lab/bot/internal/delivery/tasks"
	"github.com/microcontent-lab/bot/internal/delivery/telegram"
	"github.com/microcontent-lab/bot/internal/pkg/logx"
	"github.com/microcontent-lab/bot/internal/storage/postgres"
	"github.com/microcontent-lab/bot/internal/usecase"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)

	if err := queue.Ping(cfg.RedisAddr); err != nil {
		log.Fatal("Redis не отвечает — запусти инфраструктуру: make up", zap.Error(err))
	}
	pool, err := postgres.NewPool(context.Background(), cfg.DatabaseDSN)
	if err != nil {
		log.Fatal("база не отвечает — запусти инфраструктуру и примени миграции: make up && make migrate", zap.Error(err))
	}
	defer pool.Close()

	// Источники статей — российские сайты, ходим напрямую, без прокси.
	articles, err := fetcher.New("")
	if err != nil {
		log.Fatal("не могу настроить сборщик статей", zap.Error(err))
	}

	// Сценарист GigaChat: у ИИ свои таймауты — генерация не мгновенная.
	aiClient, err := ai.NewClient(90 * time.Second)
	if err != nil {
		log.Fatal("не могу настроить клиент GigaChat", zap.Error(err))
	}
	if cfg.GigaChat.Key == "" {
		log.Warn("GIGACHAT_KEY пуст — сценарии писать нечем, карточки будут падать на этапе сценария")
	}
	scope := cfg.GigaChat.Scope
	if scope == "" {
		scope = ai.DefaultScope
	}
	scripts := ai.NewGigaChat(cfg.GigaChat.Key, scope, aiClient)

	// Сообщения админу летят тем же ботом Telegram; без назначенного админа — просто не летят.
	var admin usecase.AdminNotifier
	if cfg.Telegram.AdminID != 0 {
		bot, err := telegram.NewBot(cfg.Telegram.Token, cfg.Telegram.ProxyURL, log)
		if err != nil {
			log.Warn("админ-уведомления недоступны", zap.Error(err))
		} else {
			admin = adminNotify{bot: bot, chatID: cfg.Telegram.AdminID}
		}
	} else {
		log.Warn("TELEGRAM_ADMIN_ID не задан — воркер не сможет писать админу о сбоях")
	}

	uc := usecase.New(usecase.Deps{
		Items:    postgres.NewItems(pool),
		Articles: articles,
		Scripts:  scripts,
		Admin:    admin,
	})
	worker := &tasks.ProcessHandler{Log: log, Process: uc.Process}
	server := queue.NewServer(cfg.RedisAddr, queue.DefaultQueue)
	if err := server.Run(tasks.NewMux(worker)); err != nil {
		log.Fatal("воркер остановился с ошибкой", zap.Error(err))
	}
}

// adminNotify шлёт админу текст через бота Telegram; реализует порт AdminNotifier на уровне сборки.
type adminNotify struct {
	bot    *telegram.Bot
	chatID int64
}

// Notify отправляет сообщение админу.
func (n adminNotify) Notify(ctx context.Context, text string) error {
	return n.bot.SendMessage(ctx, n.chatID, text)
}
