package telegram

// СЛОЙ: delivery (выход). ЗАДАЧА: шаг 14.
// ОТВЕТСТВЕННОСТЬ: публикация поста в канал; реализует порт Publisher.
// РЕАЛИЗУЕТ ПОРТ: Publisher.
// МОЖНО ИМПОРТИРОВАТЬ: internal/usecase, internal/domain.
// НЕЛЬЗЯ: менять статусы Item/Publication — это делает usecase.
// ГОТОВО, КОГДА: пост уходит в Telegram-канал.
