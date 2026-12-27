package telegram

// СЛОЙ: delivery. ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: раскладывать апдейты Bot API по хендлерам.
// МОЖНО ИМПОРТИРОВАТЬ: strings, zap.
// НЕЛЬЗЯ: решать бизнес-задачи.
// ГОТОВО, КОГДА: апдейт уходит в нужный хендлер/колбэк.

import (
	"context"
	"strings"

	"go.uber.org/zap"
)

// Router — маршруты бота: какое событие каким обработчиком разбирается.
type Router struct {
	Add *AddHandler
	Log *zap.Logger
}

// Handle отдаёт сообщение обработчику: «/add …» — команде /add, остальное — подсказке.
// События без сообщения (кнопки, вложения) появятся на шаге 16 — пока пропускаются.
func (r *Router) Handle(ctx context.Context, u Update) {
	m := u.Message
	if m == nil || m.From == nil || m.Chat == nil {
		return
	}
	if cmd, arg, _ := strings.Cut(m.Text, " "); cmd == "/add" {
		if err := r.Add.Handle(ctx, m, arg); err != nil {
			r.log().Warn("команда /add отклонена", zap.Error(err))
		}
		return
	}
	r.Add.Hint(ctx, m)
}

// log даёт логгер маршрутизатора; без него — пустышка.
func (r *Router) log() *zap.Logger {
	if r.Log == nil {
		return zap.NewNop()
	}
	return r.Log
}
