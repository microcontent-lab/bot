package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: сущность Item, её статусы и правила переходов между ними.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (fmt, time).
// НЕЛЬЗЯ: импортировать internal/, внешние пакеты; знать про БД, HTTP, очередь.
// ГОТОВО, КОГДА: переходы описаны методом на Item и покрыты табличным тестом.

import (
	"fmt"
	"time"
)

// ItemStatus — статус карточки: лампа на светофоре процесса.
type ItemStatus string

// Все статусы Item. В детском режиме: extracting = «собираем факты»,
// summarizing = «пишем сценарий».
const (
	StatusNew                ItemStatus = "new"
	StatusDownloading        ItemStatus = "downloading"
	StatusExtracting         ItemStatus = "extracting"
	StatusSummarizing        ItemStatus = "summarizing"
	StatusGeneratingAssets   ItemStatus = "generating_assets"
	StatusAwaitingModeration ItemStatus = "awaiting_moderation"
	StatusApproved           ItemStatus = "approved"
	StatusPublishing         ItemStatus = "publishing"
	StatusPublished          ItemStatus = "published"
	StatusRejected           ItemStatus = "rejected"
	StatusFailed             ItemStatus = "failed"
)

// routes — карта светофора: из какого статуса в какие можно. Чего нет в списке — запрещено.
var routes = map[ItemStatus][]ItemStatus{
	StatusNew:                {StatusDownloading, StatusExtracting, StatusFailed},
	StatusDownloading:        {StatusExtracting, StatusFailed},
	StatusExtracting:         {StatusSummarizing, StatusFailed},
	StatusSummarizing:        {StatusGeneratingAssets, StatusFailed},
	StatusGeneratingAssets:   {StatusAwaitingModeration, StatusFailed},
	StatusAwaitingModeration: {StatusApproved, StatusRejected, StatusGeneratingAssets},
	StatusApproved:           {StatusPublishing},
	StatusPublishing:         {StatusPublished, StatusFailed},
	StatusPublished:          {},
	StatusRejected:           {StatusNew},
	StatusFailed:             {StatusNew},
}

// Item — карточка задания: статья на входе, история-сценарий и посты на выходе.
type Item struct {
	ID        int64
	Question  Question
	SourceURL string  // ссылка-источник фактов; пустая, если вход без ссылки
	Script    *Script // история из сцен; nil, пока сценарий не написан (шаг 13)
	Status    ItemStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewItem создаёт карточку в статусе new; карточка без вопроса — плохие данные.
func NewItem(q Question) (*Item, error) {
	if q.Text == "" {
		return nil, NewValidation("карточка без вопроса", ErrEmptyQuestion)
	}
	now := time.Now()
	return &Item{Question: q, Status: StatusNew, CreatedAt: now, UpdatedAt: now}, nil
}

// Can отвечает: разрешён ли переход из текущего статуса в to.
func (i *Item) Can(to ItemStatus) bool {
	for _, s := range routes[i.Status] {
		if s == to {
			return true
		}
	}
	return false
}

// Move переводит карточку в статус to; запрещённый переход — ErrInvalidTransition.
func (i *Item) Move(to ItemStatus) error {
	if !i.Can(to) {
		return fmt.Errorf("переход %s → %s: %w", i.Status, to, ErrInvalidTransition)
	}
	i.Status = to
	i.UpdatedAt = time.Now()
	return nil
}
