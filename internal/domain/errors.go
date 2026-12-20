package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 6.
// ОТВЕТСТВЕННОСТЬ: ошибки-сентинелы (ErrNotFound, ErrInvalidStatusTransition и др.), UpstreamError, ValidationError, функция IsRetryable.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (errors, fmt).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: IsRetryable — единое правило ретраев, его вызывает delivery/tasks.
