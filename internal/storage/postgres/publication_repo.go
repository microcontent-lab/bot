package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 14.
// ОТВЕТСТВЕННОСТЬ: PublicationRepository для таблицы publications.
// РЕАЛИЗУЕТ ПОРТ: PublicationRepository.
// МОЖНО ИМПОРТИРОВАТЬ: pgx, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: ErrNoRows -> domain.ErrNotFound.
