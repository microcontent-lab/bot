package domain

// Табличный тест переходов Item: покрывает ВСЕ пары «из статуса → в статус».

import (
	"errors"
	"testing"
)

// allStatuses — полный список статусов для перебора всех пар.
var allStatuses = []ItemStatus{
	StatusNew,
	StatusDownloading,
	StatusExtracting,
	StatusSummarizing,
	StatusGeneratingAssets,
	StatusAwaitingModeration,
	StatusApproved,
	StatusPublishing,
	StatusPublished,
	StatusRejected,
	StatusFailed,
}

// TestItemTable пробегает все 121 пару и сверяет с картой маршрутов:
// разрешённый переход проходит без ошибки, запрещённый даёт ErrInvalidTransition.
func TestItemTable(t *testing.T) {
	for _, from := range allStatuses {
		for _, to := range allStatuses {
			want := false
			for _, s := range routes[from] {
				if s == to {
					want = true
					break
				}
			}
			t.Run(string(from)+"→"+string(to), func(t *testing.T) {
				it := &Item{Status: from}
				if got := it.Can(to); got != want {
					t.Fatalf("Can(%s → %s) = %v, ждали %v", from, to, got, want)
				}
				err := it.Move(to)
				if want && err != nil {
					t.Fatalf("переход %s → %s должен пройти, ошибка: %v", from, to, err)
				}
				if !want && !errors.Is(err, ErrInvalidTransition) {
					t.Fatalf("переход %s → %s должен быть запрещён, ошибка: %v", from, to, err)
				}
			})
		}
	}
}

// TestMoveSetsStatus: разрешённый переход действительно меняет статус.
func TestMoveSetsStatus(t *testing.T) {
	it := &Item{Status: StatusNew}
	if err := it.Move(StatusDownloading); err != nil {
		t.Fatalf("не ждали ошибки: %v", err)
	}
	if it.Status != StatusDownloading {
		t.Fatalf("статус %s, ждали %s", it.Status, StatusDownloading)
	}
}

// TestNewItemEmpty: карточка без вопроса не создаётся.
func TestNewItemEmpty(t *testing.T) {
	_, err := NewItem(Question{})
	if !errors.Is(err, ErrEmptyQuestion) {
		t.Fatalf("ждали ErrEmptyQuestion, получили: %v", err)
	}
}
