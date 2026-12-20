package tasks

// СЛОЙ: delivery. ЗАДАЧА: шаг 11.
// ОТВЕТСТВЕННОСТЬ: задача «обработать item» -> usecase.Process; ретраи через domain.IsRetryable + asynq.SkipRetry.
// МОЖНО ИМПОРТИРОВАТЬ: asynq, internal/usecase, internal/domain.
// НЕЛЬЗЯ: решать бизнес-логику обработки.
// ГОТОВО, КОГДА: retryable/permanent обрабатываются по правилу домена.
