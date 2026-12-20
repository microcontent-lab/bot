package ai

// СЛОЙ: adapter. ЗАДАЧА: шаг 12.
// ОТВЕТСТВЕННОСТЬ: Summarizer + CoverGenerator на GigaChat (текст и обложка на старте).
// РЕАЛИЗУЕТ ПОРТЫ: Summarizer, CoverGenerator.
// МОЖНО ИМПОРТИРОВАТЬ: internal/domain, internal/adapter/ai (client).
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: пустой ответ ИИ -> domain.ErrEmptyAIResult.
