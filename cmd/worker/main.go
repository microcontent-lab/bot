package main

// ФАЙЛ: cmd/worker/main.go
// СЛОЙ: точка входа процесса worker. ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: собрать зависимости и запустить потребителя задач Asynq.
// НЕЛЬЗЯ: писать здесь бизнес-логику — она живёт в internal/usecase.

import (
	"fmt"
	"os"

	"go.uber.org/zap"

	queue "github.com/microcontent-lab/bot/internal/adapter/queue/asynq"
	"github.com/microcontent-lab/bot/internal/config"
	"github.com/microcontent-lab/bot/internal/delivery/tasks"
	"github.com/microcontent-lab/bot/internal/pkg/logx"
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

	// До шага 12 работа по карточке не подключена: воркер берёт задачу и логирует её.
	worker := &tasks.ProcessHandler{Log: log}
	server := queue.NewServer(cfg.RedisAddr, queue.DefaultQueue)
	if err := server.Run(tasks.NewMux(worker)); err != nil {
		log.Fatal("воркер остановился с ошибкой", zap.Error(err))
	}
}
