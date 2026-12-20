package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 8.
// ОТВЕТСТВЕННОСТЬ: ItemRepository — Save/Get/List по таблице items.
// РЕАЛИЗУЕТ ПОРТ: ItemRepository.
// МОЖНО ИМПОРТИРОВАТЬ: pgx, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: sql.ErrNoRows маппится в domain.ErrNotFound.
