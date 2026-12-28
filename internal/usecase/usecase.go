package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 8 (feat/ports).
// ОТВЕТСТВЕННОСТЬ: структура Usecase + конструктор New(deps), куда прилетают все порты.
// МОЖНО ИМПОРТИРОВАТЬ: ничего (только типы этого пакета).
// НЕЛЬЗЯ: создавать адаптеры/подключения — зависимости приходят из cmd через DI.
// ГОТОВО, КОГДА: New собирает все порты в структуру.

// Deps — набор портов для New; каждое поле обязательное.
type Deps struct {
	Items       ItemRepository
	Assets      AssetRepository
	Pubs        PublicationRepository
	Moderations ModerationRepository
	Blobs       BlobStorage
	Tasks       TaskEnqueuer
	Articles    ArticleFetcher
	Summary     Summarizer
	Scripts     ScriptWriter // шаг 13: сценарий истории из сцен
	Covers      CoverGenerator
	Voice       SpeechSynthesizer
	Video       VideoRenderer
	Diagrams    DiagramRenderer
	Publisher   Publisher
	Admin       AdminNotifier
}

// Usecase — вся бизнес-логика проекта; порты держит внутри Deps.
type Usecase struct {
	Deps
}

// New собирает Usecase из всех портов; полноту набора (ничего не забыли)
// проверяет сборка в main, где порты получают реализации.
func New(d Deps) *Usecase {
	return &Usecase{Deps: d}
}
