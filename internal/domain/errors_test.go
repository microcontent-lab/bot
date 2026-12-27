package domain

// Проверки единого правила ретраев: таблица «ошибка → повторять или нет».

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// TestIsRetryable: каждое правило ретрая — одной строкой таблицы.
func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"нет ошибки", nil, false},
		{"сломался сервис", NewUpstream("gigachat", errors.New("таймаут")), true},
		{"сервис внутри обёртки", fmt.Errorf("шаг 3: %w", NewUpstream("minio", errors.New("5xx"))), true},
		{"плохие данные", NewValidation("пустой вопрос", ErrEmptyQuestion), false},
		{"не найдено", ErrNotFound, false},
		{"запрещённый переход", ErrInvalidTransition, false},
		{"пустой ответ ИИ", ErrEmptyAIResult, true},
		{"сломанный сюжет", ErrBadScript, true},
		{"брак ИИ внутри «плохих данных»", NewValidation("сцена 1 без ключевого слова", ErrBadScript), true},
		{"пустой ответ ИИ внутри «плохих данных»", NewValidation("история без сцен", ErrEmptyAIResult), true},
		{"истекло время", context.DeadlineExceeded, true},
		{"нас отменили", context.Canceled, false},
		{"незнакомая ошибка", errors.New("что-то странное"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsRetryable(c.err); got != c.want {
				t.Fatalf("IsRetryable(%v) = %v, ждали %v", c.err, got, c.want)
			}
		})
	}
}

// TestAdminSentinels: сентинелы прав доступа и повтора не ретраятся.
func TestAdminSentinels(t *testing.T) {
	if IsRetryable(ErrNotAdmin) {
		t.Fatal("ErrNotAdmin не должен ретраиться")
	}
	if IsRetryable(ErrAlreadyPublished) {
		t.Fatal("ErrAlreadyPublished не должен ретраиться")
	}
}
