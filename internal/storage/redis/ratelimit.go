package redis

// СЛОЙ: storage. ЗАДАЧА: этап 2+.
// ОТВЕТСТВЕННОСТЬ: лимиты запросов к источникам.
// МОЖНО ИМПОРТИРОВАТЬ: internal/domain, redis/client.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: превышение лимита -> domain.ErrRateLimited.
