package asynq

// СЛОЙ: adapter. ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: подключение к Redis — постановщик задач (asynq.Client) и исполнитель (asynq.Server).
// МОЖНО ИМПОРТИРОВАТЬ: asynq, fmt.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: постановщик и исполнитель собираются из адреса Redis и имени очереди.

import (
	"fmt"

	libasynq "github.com/hibiken/asynq"
)

// concurrency — сколько задач воркер делает одновременно. Работа тяжёлая (озвучка,
// сборка ролика), поэтому больше двух на одной машине не запускаем.
const concurrency = 2

// NewClient открывает постановщика задач в Redis по адресу addr; после работы закрыть Close.
func NewClient(addr string) *libasynq.Client {
	return libasynq.NewClient(libasynq.RedisClientOpt{Addr: addr})
}

// Ping проверяет, что Redis отвечает; не отвечает — ошибка с адресом.
func Ping(addr string) error {
	client := NewClient(addr)
	defer func() { _ = client.Close() }()
	if err := client.Ping(); err != nil {
		return fmt.Errorf("не отвечает Redis по адресу %s: %w", addr, err)
	}
	return nil
}

// NewServer собирает исполнителя задач: слушает очередь queue в Redis по адресу addr.
func NewServer(addr, queue string) *libasynq.Server {
	return libasynq.NewServer(libasynq.RedisClientOpt{Addr: addr}, libasynq.Config{
		Concurrency: concurrency,
		Queues:      map[string]int{queue: 1},
		LogLevel:    libasynq.WarnLevel, // ход работы пишем сами; от asynq — только предупреждения
	})
}
