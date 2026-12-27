package usecase

// Ingest на фейковых портах: ссылка, мусор, дубль, отказ очереди. Без базы и Redis.

import (
	"context"
	"fmt"

	"github.com/microcontent-lab/bot/internal/domain"
)

// fakeItems — хранилище карточек в памяти.
type fakeItems struct {
	byURL map[string]*domain.Item
	saved []*domain.Item
	err   error // если задана, поиск по ссылке падает этой ошибкой
}

// newFakeItems даёт пустое хранилище.
func newFakeItems() *fakeItems {
	return &fakeItems{byURL: map[string]*domain.Item{}}
}

// Save подкладывает ID и запоминает карточку.
func (f *fakeItems) Save(_ context.Context, item *domain.Item) error {
	if item.ID == 0 {
		item.ID = int64(len(f.saved) + 1)
	}
	cp := *item
	f.saved = append(f.saved, &cp)
	f.byURL[item.SourceURL] = &cp
	return nil
}

// ByID требуется порту; в этих тестах не вызывается.
func (f *fakeItems) ByID(_ context.Context, id int64) (*domain.Item, error) {
	return nil, fmt.Errorf("карточка %d: %w", id, domain.ErrNotFound)
}

// BySourceURL ищет карточку по ссылке.
func (f *fakeItems) BySourceURL(_ context.Context, link string) (*domain.Item, error) {
	if f.err != nil {
		return nil, f.err
	}
	item, ok := f.byURL[link]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return item, nil
}

// fakeTasks — очередь в памяти: помнит, для каких карточек ставилась задача.
type fakeTasks struct {
	calls []int64
	fail  error // если задана, постановка задачи падает этой ошибкой
}

// EnqueueProcess записывает ID карточки или падает заготовленной ошибкой.
func (f *fakeTasks) EnqueueProcess(_ context.Context, itemID int64) error {
	if f.fail != nil {
		return f.fail
	}
	f.calls = append(f.calls, itemID)
	return nil
}
