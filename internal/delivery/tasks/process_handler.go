package tasks

// СЛОЙ: delivery (вход из очереди). ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: задача «обработать карточку» → работа Process; ретраи через domain.IsRetryable + asynq.SkipRetry.
// МОЖНО ИМПОРТИРОВАТЬ: asynq, internal/domain, internal/pkg/logx, zap.
// НЕЛЬЗЯ: решать бизнес-логику обработки — она живёт в usecase.Process (шаг 12).
// ГОТОВО, КОГДА: retryable возвращается в очередь как есть, permanent уходит в SkipRetry.

import (
	"context"
	"errors"
	"fmt"

	libasynq "github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/domain"
	"github.com/microcontent-lab/bot/internal/pkg/logx"
)

// ProcessHandler берёт из очереди задачу обработки карточки и вызывает работу.
type ProcessHandler struct {
	Log *zap.Logger // куда писать ход работы; nil — без логов
	// Process делает работу по карточке. До шага 12 не подключена (nil) — задача только логируется.
	Process func(ctx context.Context, itemID int64) error
}

// Handle читает ID карточки из задачи и вызывает работу.
// Битый payload и неповторяемые ошибки уходят в asynq.SkipRetry — очередь их больше не вернёт;
// повторяемые возвращаются как есть, и очередь повторит задачу сама.
func (h *ProcessHandler) Handle(ctx context.Context, t *libasynq.Task) error {
	log := h.log(ctx)

	p, err := DecodeProcess(t.Payload())
	if err != nil {
		log.Warn("задача с битым payload — больше не повторяю", zap.Error(err))
		return fmt.Errorf("%w: %w", libasynq.SkipRetry, err)
	}
	log = logx.Item(log, p.ItemID)

	if h.Process == nil {
		log.Warn("работа по карточке ещё не подключена — задача только принята")
		return nil
	}
	err = h.Process(ctx, p.ItemID)
	switch {
	case err == nil:
		log.Info("карточка обработана")
		return nil
	case errors.Is(err, context.Canceled):
		return err // задачу прервали (воркер останавливают) — очередь сама решит, что дальше
	case domain.IsRetryable(err):
		log.Warn("карточка не обработана — повторю", zap.Error(err))
		return err
	default:
		log.Error("карточка не обработана — повторять бессмысленно", zap.Error(err))
		return fmt.Errorf("%w: %w", libasynq.SkipRetry, err)
	}
}

// log даёт логгер задачи: добавляет job_id из контекста очереди; без логгера — пустышка.
func (h *ProcessHandler) log(ctx context.Context) *zap.Logger {
	if h.Log == nil {
		return zap.NewNop()
	}
	if id, ok := libasynq.GetTaskID(ctx); ok {
		return logx.Job(h.Log, id)
	}
	return h.Log
}
