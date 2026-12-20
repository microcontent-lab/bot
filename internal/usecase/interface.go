package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 7.
// ОТВЕТСТВЕННОСТЬ: ЕДИНСТВЕННЫЙ файл интерфейсов (портов) во всём проекте, на стороне потребителя.
// ПОРТЫ: ItemRepository, AssetRepository, PublicationRepository, ModerationRepository, BlobStorage, TaskEnqueuer, ArticleFetcher, Summarizer, CoverGenerator, SpeechSynthesizer, DiagramRenderer, VideoRenderer, Publisher, AdminNotifier.
// МОЖНО ИМПОРТИРОВАТЬ: context, internal/domain.
// НЕЛЬЗЯ: знать про SQLite/Postgres, HTTP, Telegram, Asynq, ONNX — только контракты.
// ГОТОВО, КОГДА: все 14 портов объявлены методами с domain-типами.
