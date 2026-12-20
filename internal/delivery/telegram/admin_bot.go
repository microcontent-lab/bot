package telegram

// СЛОЙ: delivery (вход/выход). ЗАДАЧА: шаг 10.
// ОТВЕТСТВЕННОСТЬ: клиент Bot API, прокси, long polling, graceful shutdown.
// МОЖНО ИМПОРТИРОВАТЬ: context, net/http, internal/usecase, internal/pkg/httpx.
// НЕЛЬЗЯ: содержать бизнес-логику — только транспорт до usecase.
// ГОТОВО, КОГДА: бот ходит через прокси и корректно останавливается по контексту.
