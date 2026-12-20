package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: сущность Publication, Platform, PublicationStatus.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (time).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: сущность и статусы публикации объявлены, повторная публикация не дублирует.

import "time"

// Platform — площадка публикации.
type Platform string

// Площадки: Telegram — MVP, VK и Max — этап 2.
const (
	PlatformTelegram Platform = "telegram"
	PlatformVK       Platform = "vk"
	PlatformMax      Platform = "max"
)

// knownPlatforms — разрешённые площадки; NewPublication проверяет по списку.
var knownPlatforms = map[Platform]bool{
	PlatformTelegram: true,
	PlatformVK:       true,
	PlatformMax:      true,
}

// PublicationStatus — жизнь поста на площадке.
type PublicationStatus string

// Статусы поста: ждёт отправки, опубликован, отправка сломалась.
const (
	PubPending   PublicationStatus = "pending"
	PubPublished PublicationStatus = "published"
	PubFailed    PublicationStatus = "failed"
)

// Publication — один пост одной карточки на одной площадке.
type Publication struct {
	ID          int64
	ItemID      int64
	Platform    Platform
	Status      PublicationStatus
	URL         string // ссылка на пост; появляется после публикации
	PublishedAt time.Time
}

// NewPublication создаёт пост в статусе «ждёт отправки»; площадка должна быть известна.
func NewPublication(itemID int64, p Platform) (Publication, error) {
	if !knownPlatforms[p] {
		return Publication{}, NewValidation("неизвестная площадка: "+string(p), nil)
	}
	return Publication{ItemID: itemID, Platform: p, Status: PubPending}, nil
}

// Done отмечает успешную публикацию: ссылка и время. Повтор — ErrAlreadyPublished (дубля не будет).
func (p *Publication) Done(url string, at time.Time) error {
	if p.Status == PubPublished {
		return ErrAlreadyPublished
	}
	p.Status, p.URL, p.PublishedAt = PubPublished, url, at
	return nil
}

// Fail отмечает неудачную отправку поста.
func (p *Publication) Fail() {
	p.Status = PubFailed
}
