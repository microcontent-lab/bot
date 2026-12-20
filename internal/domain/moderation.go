package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: сущность Moderation и вердикт премодерации.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (fmt, time).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: сущность премодерации объявлена, повторный вердикт безвреден.

import (
	"fmt"
	"time"
)

// ModerationStatus — вердикт взрослого по карточке.
type ModerationStatus string

// Вердикты: ждёт проверки, одобрено, завернуто.
const (
	ModerationPending  ModerationStatus = "pending"
	ModerationApproved ModerationStatus = "approved"
	ModerationRejected ModerationStatus = "rejected"
)

// Moderation — премодерация: взрослый смотрит карточку до публикации. Самый строгий этап.
type Moderation struct {
	ID        int64
	ItemID    int64
	Status    ModerationStatus
	Comment   string // что завернули и почему; при одобрении может быть пустым
	DecidedAt time.Time
	DecidedBy string // кто вынес вердикт (ник админа)
}

// NewModeration создаёт проверку в статусе «ждёт взрослого».
func NewModeration(itemID int64) Moderation {
	return Moderation{ItemID: itemID, Status: ModerationPending}
}

// Decide фиксирует вердикт. Повтор того же вердикта — без ошибки (второй клик безвреден),
// смена уже вынесенного вердикта — запрещена.
func (m *Moderation) Decide(st ModerationStatus, by, comment string) error {
	switch m.Status {
	case ModerationPending:
		// обычный путь: фиксируем вердикт ниже
	case st:
		return nil // идемпотентность: второй клик ничего не меняет
	default:
		return fmt.Errorf("вердикт %s нельзя сменить на %s: %w", m.Status, st, ErrInvalidTransition)
	}
	if st != ModerationApproved && st != ModerationRejected {
		return NewValidation("вердикт — только одобрение или отказ", nil)
	}
	m.Status, m.DecidedBy, m.DecidedAt, m.Comment = st, by, time.Now(), comment
	return nil
}
