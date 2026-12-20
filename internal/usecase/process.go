package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 11.
// ОТВЕТСТВЕННОСТЬ: оркестрация fetch -> summary -> (обложка/голос) -> awaiting_moderation -> превью админу; статус меняется ДО каждого этапа.
// МОЖНО ИМПОРТИРОВАТЬ: context, internal/domain.
// НЕЛЬЗЯ: знать про конкретные API, SQL, Telegram.
// ПОРТЫ: ItemRepository, AssetRepository, BlobStorage, ArticleFetcher, Summarizer, CoverGenerator, AdminNotifier.
// ГОТОВО, КОГДА: retryable -> возврат err (Asynq повторит), permanent -> failed + LastError + уведомление + SkipRetry.
