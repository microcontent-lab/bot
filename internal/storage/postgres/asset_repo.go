package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 11.
// ОТВЕТСТВЕННОСТЬ: AssetRepository для таблицы assets.
// РЕАЛИЗУЕТ ПОРТ: AssetRepository.
// МОЖНО ИМПОРТИРОВАТЬ: pgx, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: ErrNoRows -> domain.ErrNotFound.
