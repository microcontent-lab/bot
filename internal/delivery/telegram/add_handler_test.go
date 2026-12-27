package telegram

// Обработчик /add и маршрутизатор — на настоящем Ingest с фейковыми портами. Без сети.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
	"github.com/microcontent-lab/bot/internal/usecase"
)

const link = "https://habr.com/ru/articles/1/"

// tgItems — хранилище карточек в памяти.
type tgItems struct {
	byURL map[string]*domain.Item
	saved int
}

// Save подкладывает ID и запоминает карточку.
func (f *tgItems) Save(_ context.Context, item *domain.Item) error {
	f.saved++
	item.ID = int64(f.saved)
	cp := *item
	f.byURL[item.SourceURL] = &cp
	return nil
}

// ByID требуется порту; здесь не вызывается.
func (f *tgItems) ByID(_ context.Context, _ int64) (*domain.Item, error) {
	return nil, domain.ErrNotFound
}

// BySourceURL ищет карточку по ссылке.
func (f *tgItems) BySourceURL(_ context.Context, url string) (*domain.Item, error) {
	item, ok := f.byURL[url]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return item, nil
}

// tgTasks — очередь в памяти: считает поставленные задачи.
type tgTasks struct {
	calls []int64
}

// EnqueueProcess запоминает ID карточки.
func (f *tgTasks) EnqueueProcess(_ context.Context, itemID int64) error {
	f.calls = append(f.calls, itemID)
	return nil
}

// box — обработчик с фейками и ящиком исходящих ответов.
type box struct {
	h       *AddHandler
	items   *tgItems
	tasks   *tgTasks
	replies []string
}

// newBox собирает обработчика с админом admin (0 — админ не назначен).
func newBox(admin int64) *box {
	b := &box{items: &tgItems{byURL: map[string]*domain.Item{}}, tasks: &tgTasks{}}
	b.h = &AddHandler{Uc: usecase.New(usecase.Deps{Items: b.items, Tasks: b.tasks}), Admin: admin}
	b.h.Send = func(_ context.Context, _ int64, text string) error {
		b.replies = append(b.replies, text)
		return nil
	}
	return b
}

// msg — входящее сообщение от пользователя fromID.
func msg(fromID int64, text string) *Message {
	return &Message{MessageID: 1, From: &User{ID: fromID, Username: "u"}, Chat: &Chat{ID: fromID}, Text: text}
}

// last — последний ответ бота; пусто, если бот не отвечал.
func (b *box) last() string {
	if len(b.replies) == 0 {
		return ""
	}
	return b.replies[len(b.replies)-1]
}

// TestAddFromAdmin: админ прислал ссылку — карточка заведена, задача поставлена, админу отчитались.
func TestAddFromAdmin(t *testing.T) {
	b := newBox(7)

	if err := b.h.Handle(context.Background(), msg(7, "/add "+link), link); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if b.items.saved != 1 || len(b.tasks.calls) != 1 {
		t.Fatalf("карточек %d, задач %d — ждали по одной", b.items.saved, len(b.tasks.calls))
	}
	if !strings.Contains(b.last(), "карточка №1") {
		t.Fatalf("админу отчитались не так: %q", b.last())
	}
}

// TestAddEmpty: команда без ссылки — подсказка, ничего не заводится.
func TestAddEmpty(t *testing.T) {
	b := newBox(7)

	if err := b.h.Handle(context.Background(), msg(7, "/add"), "  "); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if !strings.Contains(b.last(), "После команды нужна ссылка") {
		t.Fatalf("ждали подсказку, получили: %q", b.last())
	}
	if b.items.saved != 0 || len(b.tasks.calls) != 0 {
		t.Fatal("пустая команда что-то завела")
	}
}

// TestAddBadLink: мусор вместо ссылки — отказ с пояснением, ничего не заводится.
func TestAddBadLink(t *testing.T) {
	b := newBox(7)

	if err := b.h.Handle(context.Background(), msg(7, "/add привет"), "привет"); err != nil {
		t.Fatalf("мусор — не ошибка бота, получили: %v", err)
	}
	if !strings.Contains(b.last(), "Не получилось") {
		t.Fatalf("ждали отказ, получили: %q", b.last())
	}
	if b.items.saved != 0 {
		t.Fatal("мусор завёл карточку")
	}
}

// TestAddDup: та же ссылка второй раз — бот сообщает, что карточка уже есть; вторая не заводится.
func TestAddDup(t *testing.T) {
	b := newBox(7)
	ctx := context.Background()

	_ = b.h.Handle(ctx, msg(7, "/add "+link), link)
	if err := b.h.Handle(ctx, msg(7, "/add "+link), link); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if !strings.Contains(b.last(), "уже есть карточка №1") {
		t.Fatalf("ждали сообщение о дубле, получили: %q", b.last())
	}
	if b.items.saved != 1 {
		t.Fatalf("дубль завёл вторую карточку: их %d", b.items.saved)
	}
}

// TestAddNotAdmin: чужой человек получает ErrNotAdmin и отказ; карточка не заводится.
func TestAddNotAdmin(t *testing.T) {
	b := newBox(7)

	err := b.h.Handle(context.Background(), msg(8, "/add "+link), link)
	if !errors.Is(err, domain.ErrNotAdmin) {
		t.Fatalf("ждали ErrNotAdmin, получили: %v", err)
	}
	if b.items.saved != 0 {
		t.Fatal("чужой завёл карточку")
	}
	if b.last() != "Эта команда только для админа." {
		t.Fatalf("ждали вежливый отказ, получили: %q", b.last())
	}
}

// TestAddNoAdmin: админ не назначен — команду не пускает никого, но показывает отправителю его ID.
func TestAddNoAdmin(t *testing.T) {
	b := newBox(0)

	err := b.h.Handle(context.Background(), msg(8, "/add "+link), link)
	if !errors.Is(err, domain.ErrNotAdmin) {
		t.Fatalf("ждали ErrNotAdmin, получили: %v", err)
	}
	if !strings.Contains(b.last(), "Твой ID в Telegram: 8") {
		t.Fatalf("отправитель не узнал свой ID: %q", b.last())
	}
}

// TestRouter: «/add …» уходит команде, другой текст — подсказке с ID отправителя,
// событие без сообщения пропускается.
func TestRouter(t *testing.T) {
	b := newBox(7)
	r := &Router{Add: b.h}
	ctx := context.Background()

	r.Handle(ctx, Update{Message: msg(7, "привет")})
	if !strings.Contains(b.last(), "ID в Telegram: 7") {
		t.Fatalf("ждали подсказку с ID, получили: %q", b.last())
	}

	r.Handle(ctx, Update{})
	if len(b.replies) != 1 {
		t.Fatalf("событие без сообщения не должно было получить ответ, ответов %d", len(b.replies))
	}

	r.Handle(ctx, Update{Message: msg(7, "/add")})
	if !strings.Contains(b.last(), "После команды нужна ссылка") {
		t.Fatalf("«/add» без ссылки должен уйти команде, получили: %q", b.last())
	}
}
