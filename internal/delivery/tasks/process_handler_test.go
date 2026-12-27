package tasks

// Обработчик задачи process без Redis: разбор payload и правило «повторять задачу или нет».

import (
	"context"
	"errors"
	"testing"

	libasynq "github.com/hibiken/asynq"

	"github.com/microcontent-lab/bot/internal/domain"
)

// TestPayload: payload кодируется и читается обратно; без ID карточки и не-JSON — ошибка.
func TestPayload(t *testing.T) {
	b, err := ProcessPayload{ItemID: 42}.Encode()
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, err := DecodeProcess(b)
	if err != nil || got.ItemID != 42 {
		t.Fatalf("прочитали %+v, ошибка: %v", got, err)
	}
	for name, raw := range map[string][]byte{
		"без ID карточки": []byte(`{"item_id":0}`),
		"не JSON":         []byte(`мусор`),
	} {
		if _, err := DecodeProcess(raw); err == nil {
			t.Fatalf("%s: ждал ошибку", name)
		}
	}
}

// ok — работа прошла без ошибки.
func ok(context.Context, int64) error { return nil }

// fails — работа падает одной и той же ошибкой.
func fails(err error) func(context.Context, int64) error {
	return func(context.Context, int64) error { return err }
}

// TestHandle: таблица «что вернула работа → что получает очередь».
func TestHandle(t *testing.T) {
	good, _ := ProcessPayload{ItemID: 7}.Encode()
	dbDown := domain.NewUpstream("postgres", errors.New("отказ"))
	cases := []struct {
		name     string
		payload  []byte
		process  func(context.Context, int64) error
		wantSkip bool  // true — очередь не должна повторять задачу
		wantIs   error // должна сохраниться в итоговой ошибке; nil — ошибки быть не должно
	}{
		{"работа ещё не подключена", good, nil, false, nil},
		{"готово без ошибки", good, ok, false, nil},
		{"брак ИИ — повторяем", good, fails(domain.NewValidation("сцена 1 без ключевого слова", domain.ErrBadScript)), false, domain.ErrBadScript},
		{"база упала — повторяем", good, fails(dbDown), false, dbDown},
		{"плохие данные — не повторяем", good, fails(domain.NewValidation("пустой вопрос", domain.ErrEmptyQuestion)), true, domain.ErrEmptyQuestion},
		{"задачу прервали — очередь решает сама", good, fails(context.Canceled), false, context.Canceled},
		{"битый payload — не повторяем", []byte("мусор"), ok, true, libasynq.SkipRetry},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := &ProcessHandler{Process: c.process}
			err := h.Handle(context.Background(), libasynq.NewTask(TypeProcess, c.payload))

			if c.wantIs == nil {
				if err != nil {
					t.Fatalf("не ждал ошибку, получили: %v", err)
				}
			} else if !errors.Is(err, c.wantIs) {
				t.Fatalf("исходная ошибка не сохранилась: %v", err)
			}
			if skip := errors.Is(err, libasynq.SkipRetry); skip != c.wantSkip {
				t.Fatalf("SkipRetry = %v, ждали %v (ошибка: %v)", skip, c.wantSkip, err)
			}
		})
	}
}

// TestHandlePassesID: обработчик передаёт работе ровно тот ID карточки, что был в задаче.
func TestHandlePassesID(t *testing.T) {
	payload, _ := ProcessPayload{ItemID: 4242}.Encode()
	var got int64
	h := &ProcessHandler{Process: func(_ context.Context, itemID int64) error {
		got = itemID
		return nil
	}}
	if err := h.Handle(context.Background(), libasynq.NewTask(TypeProcess, payload)); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got != 4242 {
		t.Fatalf("работа получила ID %d, ждали 4242", got)
	}
}
