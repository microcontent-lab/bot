package tasks

// СЛОЙ: delivery (вход из очереди). ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: регистрация обработчиков Asynq (Mux) — какой тип задачи кем берётся.
// МОЖНО ИМПОРТИРОВАТЬ: asynq.
// НЕЛЬЗЯ: содержать бизнес-логику.
// ГОТОВО, КОГДА: все задачи процесса worker зарегистрированы.

import libasynq "github.com/hibiken/asynq"

// NewMux собирает маршруты воркера. Сейчас одна: задача process → обработчик p.
func NewMux(p *ProcessHandler) *libasynq.ServeMux {
	mux := libasynq.NewServeMux()
	mux.HandleFunc(TypeProcess, p.Handle)
	return mux
}
