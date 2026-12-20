package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 13.
// ОТВЕТСТВЕННОСТЬ: ModerationRepository для таблицы moderations.
// РЕАЛИЗУЕТ ПОРТ: ModerationRepository.
// МОЖНО ИМПОРТИРОВАТЬ: pgx, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: ErrNoRows -> domain.ErrNotFound.
