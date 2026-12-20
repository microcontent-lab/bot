package asynq

// СЛОЙ: adapter. ЗАДАЧА: шаг 9.
// ОТВЕТСТВЕННОСТЬ: реализация порта TaskEnqueuer поверх asynq.Client.
// РЕАЛИЗУЕТ ПОРТ: TaskEnqueuer.
// МОЖНО ИМПОРТИРОВАТЬ: asynq, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: ставит задачи process/publish в Redis.
