package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 13.
// ОТВЕТСТВЕННОСТЬ: Approve / Reject / Retry; проверка что нажал админ; идемпотентность повторного клика.
// МОЖНО ИМПОРТИРОВАТЬ: context, internal/domain.
// НЕЛЬЗЯ: знать про кнопки Telegram и SQL.
// ПОРТЫ: ItemRepository, ModerationRepository, TaskEnqueuer.
// ГОТОВО, КОГДА: повторный клик не ломает состояние; не-админ -> ErrNotAdmin.
