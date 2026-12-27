package asynq

// СЛОЙ: adapter. ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: реализация порта TaskEnqueuer поверх asynq.Client.
// РЕАЛИЗУЕТ ПОРТ: TaskEnqueuer.
// МОЖНО ИМПОРТИРОВАТЬ: context, fmt, asynq, internal/domain, internal/delivery/tasks.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: ставит задачу process в Redis.

import (
	"context"
	"fmt"

	libasynq "github.com/hibiken/asynq"

	"github.com/microcontent-lab/bot/internal/delivery/tasks"
	"github.com/microcontent-lab/bot/internal/domain"
)

// DefaultQueue — имя рабочей очереди; тесты берут свои имена, чтобы не мешать ей.
const DefaultQueue = "default"

// Enqueuer ставит задачи в очередь Redis через asynq.Client.
// Тип задачи и её данные (payload) — общий контракт из delivery/tasks: оттуда же их читает воркер.
type Enqueuer struct {
	client *libasynq.Client
	queue  string
}

// NewEnqueuer собирает постановщика задач: client — связь с Redis, queue — в какую очередь ставить.
func NewEnqueuer(client *libasynq.Client, queue string) *Enqueuer {
	return &Enqueuer{client: client, queue: queue}
}

// EnqueueProcess ставит задачу обработки карточки.
// Redis не отвечает — UpstreamError: попытку можно повторить.
func (e *Enqueuer) EnqueueProcess(ctx context.Context, itemID int64) error {
	payload, err := tasks.ProcessPayload{ItemID: itemID}.Encode()
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx,
		libasynq.NewTask(tasks.TypeProcess, payload), libasynq.Queue(e.queue))
	if err != nil {
		return domain.NewUpstream("redis",
			fmt.Errorf("не могу поставить задачу для карточки %d: %w", itemID, err))
	}
	return nil
}
