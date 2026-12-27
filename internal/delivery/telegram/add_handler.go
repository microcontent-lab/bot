package telegram

// СЛОЙ: delivery. ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: команда /add -> usecase.Ingest.
// МОЖНО ИМПОРТИРОВАТЬ: context, fmt, strings, zap, internal/domain, internal/usecase.
// НЕЛЬЗЯ: парсить ссылку и писать в БД здесь.
// ГОТОВО, КОГДА: /add вызывает Ingest и отвечает админу.

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/domain"
	"github.com/microcontent-lab/bot/internal/usecase"
)

// AddHandler разбирает команду /add и отвечает отправителю.
type AddHandler struct {
	Uc    *usecase.Usecase
	Admin int64 // числовой ID админа; 0 — админ ещё не назначен, тогда команду не пускает никого
	Send  func(ctx context.Context, chatID int64, text string) error
	Log   *zap.Logger
}

// Handle вызывает Ingest для ссылки из команды. Не админ — domain.ErrNotAdmin и вежливый отказ.
func (h *AddHandler) Handle(ctx context.Context, m *Message, arg string) error {
	if m.From.ID != h.Admin {
		err := fmt.Errorf("%w: прислал id=%d (@%s)", domain.ErrNotAdmin, m.From.ID, m.From.Username)
		if h.Admin == 0 {
			h.reply(ctx, m, fmt.Sprintf(
				"Админ ещё не назначен. Твой ID в Telegram: %d\nВставь его в .env (TELEGRAM_ADMIN_ID) и перезапусти бота.",
				m.From.ID))
		} else {
			h.reply(ctx, m, "Эта команда только для админа.")
		}
		return err
	}

	arg = strings.TrimSpace(arg)
	if arg == "" {
		h.reply(ctx, m, "После команды нужна ссылка на статью:\n/add https://habr.com/ru/articles/123/")
		return nil
	}
	id, dup, err := h.Uc.Ingest(ctx, arg)
	switch {
	case err != nil:
		h.reply(ctx, m, "Не получилось: "+err.Error())
	case dup:
		h.reply(ctx, m, fmt.Sprintf("По этой ссылке уже есть карточка №%d — новая не нужна.", id))
	default:
		h.reply(ctx, m, fmt.Sprintf("Готово: карточка №%d создана, задача стоит в очереди.", id))
	}
	return nil
}

// Hint отвечает на любое сообщение вне команд: называет отправителю его ID в Telegram.
// Так владелец узнаёт число для TELEGRAM_ADMIN_ID.
func (h *AddHandler) Hint(ctx context.Context, m *Message) {
	h.reply(ctx, m, fmt.Sprintf(
		"Пока я умею одно — принять ссылку на статью:\n/add https://habr.com/ru/articles/123/\n\nТвой ID в Telegram: %d",
		m.From.ID))
}

// reply отправляет текст в тот же диалог; не отправился — пишет в лог, повторять нечем.
func (h *AddHandler) reply(ctx context.Context, m *Message, text string) {
	if err := h.Send(ctx, m.Chat.ID, text); err != nil {
		h.log().Warn("не смог ответить в Telegram", zap.Int64("chat_id", m.Chat.ID), zap.Error(err))
	}
}

// log даёт логгер обработчика; без него — пустышка.
func (h *AddHandler) log() *zap.Logger {
	if h.Log == nil {
		return zap.NewNop()
	}
	return h.Log
}
