package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 8 (feat/ports).
// ОТВЕТСТВЕННОСТЬ: ЕДИНСТВЕННЫЙ файл интерфейсов (портов) во всём проекте, на стороне потребителя.
// ПОРТЫ: ItemRepository, AssetRepository, PublicationRepository, ModerationRepository, BlobStorage, TaskEnqueuer, ArticleFetcher, Summarizer, CoverGenerator, SpeechSynthesizer, DiagramRenderer, VideoRenderer, Publisher, AdminNotifier.
// МОЖНО ИМПОРТИРОВАТЬ: context, internal/domain.
// НЕЛЬЗЯ: знать про SQLite/Postgres, HTTP, Telegram, Asynq, ONNX — только контракты.
// ГОТОВО, КОГДА: все 14 портов объявлены методами с domain-типами.

import (
	"context"

	"github.com/microcontent-lab/bot/internal/domain"
)

// ItemRepository — хранение и выдача карточек Item.
type ItemRepository interface {
	// Save создаёт карточку или обновляет её поля.
	Save(ctx context.Context, item *domain.Item) error
	// ByID возвращает карточку по ID; если нет — domain.ErrNotFound.
	ByID(ctx context.Context, id int64) (*domain.Item, error)
	// BySourceURL возвращает карточку по ссылке-источнику; если нет — domain.ErrNotFound.
	// Нужен, чтобы одна и та же статья не заводила две карточки.
	BySourceURL(ctx context.Context, link string) (*domain.Item, error)
}

// AssetRepository — файлы-детали карточки (обложка, карточки, аудио, видео).
type AssetRepository interface {
	// Save создаёт запись файла или обновляет её.
	Save(ctx context.Context, asset *domain.Asset) error
	// ByItem возвращает все файлы карточки.
	ByItem(ctx context.Context, itemID int64) ([]domain.Asset, error)
}

// PublicationRepository — посты карточки на площадках.
type PublicationRepository interface {
	// Save создаёт запись поста или обновляет её.
	Save(ctx context.Context, pub *domain.Publication) error
	// ByItem возвращает все посты карточки.
	ByItem(ctx context.Context, itemID int64) ([]domain.Publication, error)
}

// ModerationRepository — вердикты премодерации.
type ModerationRepository interface {
	// Save создаёт запись проверки или обновляет её.
	Save(ctx context.Context, mod *domain.Moderation) error
	// ByItem возвращает все проверки карточки.
	ByItem(ctx context.Context, itemID int64) ([]domain.Moderation, error)
}

// BlobStorage — склад файлов (MinIO): ключ → содержимое.
// []byte — для MVP; потоки добавим позже, если понадобится.
type BlobStorage interface {
	// Put кладёт файл под ключом key.
	Put(ctx context.Context, key string, data []byte, contentType string) error
	// Get читает файл по ключу; если нет — domain.ErrNotFound.
	Get(ctx context.Context, key string) ([]byte, error)
	// Remove удаляет файл по ключу.
	Remove(ctx context.Context, key string) error
}

// TaskEnqueuer — очередь задач (Asynq): воркер забирает и делает тяжёлую работу.
type TaskEnqueuer interface {
	// EnqueueProcess ставит задачу обработки карточки (статья → сценарий → ассеты).
	EnqueueProcess(ctx context.Context, itemID int64) error
}

// ArticleFetcher — достаёт статью по ссылке (Хабр, Википедия, универсальный).
type ArticleFetcher interface {
	// Fetch возвращает статью по URL; текст статьи приезжает полем Body.
	Fetch(ctx context.Context, url string) (domain.Article, error)
}

// Summarizer — собирает факты из статьи своими словами (этап «собираем факты»).
type Summarizer interface {
	// Summarize превращает статью в выжимку фактов.
	Summarize(ctx context.Context, article domain.Article) (domain.Summary, error)
}

// ScriptWriter — сценарист: превращает статью в историю из сцен с ключевыми словами.
// Новый порт шага 13 (feat/ai-script) — добавлен к каноничным четырнадцати; на подтверждении.
type ScriptWriter interface {
	// Write возвращает сценарий по статье: 6–10 сцен, у каждой текст и ключевое слово.
	Write(ctx context.Context, article domain.Article) (domain.Script, error)
}

// CoverGenerator — рисует картинку по текстовой подсказке (обложка, карточки).
type CoverGenerator interface {
	// Cover рисует картинку; результат — файл в хранилище.
	Cover(ctx context.Context, prompt domain.ImagePrompt) (domain.Image, error)
}

// SpeechSynthesizer — озвучка текста сцены (Silero, запас SpeechKit).
type SpeechSynthesizer interface {
	// Speak возвращает аудио озвучки текста; байты кладём в склад через BlobStorage.
	Speak(ctx context.Context, text string) ([]byte, error)
}

// VideoRenderer — собирает вертикальный шортс: фон + крупные субтитры + аудио.
type VideoRenderer interface {
	// Render склеивает mp4: audioKeys[i] соответствует Scenes[i] (аудио по сценам),
	// bgKey — статичный CC0-кадр (режим A). Возвращает ключ собранного mp4.
	Render(ctx context.Context, script domain.Script, bgKey string, audioKeys []string) (string, error)
}

// DiagramRenderer — схемы Mermaid через Kroki (этап 2, порт заявляем сейчас).
type DiagramRenderer interface {
	// Diagram рисует картинку из текста схемы; результат — файл в хранилище.
	Diagram(ctx context.Context, source string) (domain.Image, error)
}

// Publisher — отправка поста на площадку (Telegram, VK, Max).
type Publisher interface {
	// Publish отправляет пост и возвращает ссылку на опубликованный пост.
	Publish(ctx context.Context, post domain.Post, platform domain.Platform) (string, error)
}

// AdminNotifier — сообщения админу (статусы, превью, вопросы).
type AdminNotifier interface {
	// Notify отправляет админу текстовое сообщение.
	Notify(ctx context.Context, text string) error
}
