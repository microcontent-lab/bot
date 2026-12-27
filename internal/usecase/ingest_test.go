package usecase

// Таблица «что пришло в Ingest → что получилось»: ссылка, мусор, дубль, отказ очереди, отказ базы.

import (
	"context"
	"errors"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

const link = "https://habr.com/ru/articles/1/"

// TestIngestNew: ссылка заводит ровно одну карточку с нормализованной ссылкой и одну задачу с её ID.
func TestIngestNew(t *testing.T) {
	items, tasks := newFakeItems(), &fakeTasks{}
	uc := New(Deps{Items: items, Tasks: tasks})

	id, dup, err := uc.Ingest(context.Background(), " HTTPS://Habr.com/ru/articles/1/#top ")
	if err != nil || dup || id != 1 {
		t.Fatalf("id=%d dup=%v err=%v; ждали id=1, dup=false, без ошибки", id, dup, err)
	}
	if len(items.saved) != 1 {
		t.Fatalf("карточек %d, ждали 1", len(items.saved))
	}
	if got := items.saved[0]; got.SourceURL != link || got.Status != domain.StatusNew {
		t.Fatalf("карточка записалась не так: %+v", got)
	}
	if len(tasks.calls) != 1 || tasks.calls[0] != id {
		t.Fatalf("задачи %v, ждали одну с ID %d", tasks.calls, id)
	}
}

// TestIngestBadInput: мусор вместо ссылки — ValidationError (не ретраится), ничего не создаётся.
func TestIngestBadInput(t *testing.T) {
	for _, raw := range []string{"", "   ", "привет", "ftp://habr.com/x", "habr.com/ru/articles/1"} {
		t.Run(raw, func(t *testing.T) {
			items, tasks := newFakeItems(), &fakeTasks{}
			uc := New(Deps{Items: items, Tasks: tasks})

			_, dup, err := uc.Ingest(context.Background(), raw)
			var ve *domain.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("ждали ValidationError, получили: %v", err)
			}
			if dup || len(items.saved) != 0 || len(tasks.calls) != 0 {
				t.Fatalf("мусор что-то создал: карточек %d, задач %d", len(items.saved), len(tasks.calls))
			}
			if domain.IsRetryable(err) {
				t.Fatal("мусор вместо ссылки ретраить не нужно")
			}
		})
	}
}

// TestIngestDup: карточка по ссылке уже есть — новая не заводится; задачу ставим, только если работа не началась.
func TestIngestDup(t *testing.T) {
	cases := []struct {
		name   string
		status domain.ItemStatus
		want   int // сколько задач должно стоять в очереди после второго запроса
	}{
		{"работа уже идёт — задачу не дублируем", domain.StatusExtracting, 0},
		{"работа не началась — задачу ставим заново", domain.StatusNew, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			items, tasks := newFakeItems(), &fakeTasks{}
			old := &domain.Item{ID: 5, Question: domain.Question{Text: link}, SourceURL: link, Status: c.status}
			if err := items.Save(context.Background(), old); err != nil {
				t.Fatalf("не ждал ошибку: %v", err)
			}
			uc := New(Deps{Items: items, Tasks: tasks})

			id, dup, err := uc.Ingest(context.Background(), link)
			if err != nil || !dup || id != 5 {
				t.Fatalf("id=%d dup=%v err=%v; ждали id=5, dup=true, без ошибки", id, dup, err)
			}
			if len(items.saved) != 1 {
				t.Fatalf("дубль создал вторую карточку: их %d", len(items.saved))
			}
			if len(tasks.calls) != c.want {
				t.Fatalf("задач %d (%v), ждали %d", len(tasks.calls), tasks.calls, c.want)
			}
		})
	}
}

// TestNormURL: таблица нормализации — метки перехода и якорь убираются, остальные параметры остаются.
func TestNormURL(t *testing.T) {
	cases := []struct{ raw, want string }{
		{" HTTPS://Habr.com/ru/articles/1/#top ", "https://habr.com/ru/articles/1/"},
		{"https://habr.com/ru/articles/1/?utm_source=telegram&UTM_medium=social", "https://habr.com/ru/articles/1/"},
		{"https://habr.com/x?page=2&utm_campaign=week", "https://habr.com/x?page=2"},
		{"https://habr.com/x?b=2&a=1", "https://habr.com/x?a=1&b=2"},
	}
	for _, c := range cases {
		got, err := normURL(c.raw)
		if err != nil || got != c.want {
			t.Fatalf("normURL(%q) = %q, ошибка %v; ждали %q", c.raw, got, err, c.want)
		}
	}
}

// TestIngestDupTrackingLink: ссылка с метками перехода — дубль чистой ссылки, вторая карточка не заводится.
func TestIngestDupTrackingLink(t *testing.T) {
	ctx := context.Background()
	items, tasks := newFakeItems(), &fakeTasks{}
	uc := New(Deps{Items: items, Tasks: tasks})

	first, _, err := uc.Ingest(ctx, link)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	second, dup, err := uc.Ingest(ctx, link+"?utm_source=telegram&utm_medium=social")
	if err != nil || !dup || second != first {
		t.Fatalf("id=%d dup=%v err=%v; ждали ту же карточку %d с dup=true", second, dup, err, first)
	}
	if len(items.saved) != 1 {
		t.Fatalf("ссылка с меткой завела вторую карточку: их %d", len(items.saved))
	}
}

// TestIngestQueueDown: карточка сохранилась, очередь отказала — ошибка наружу и карточка остаётся одна;
// повторный запрос той же ссылки задачу доставляет, не создавая вторую карточку.
func TestIngestQueueDown(t *testing.T) {
	ctx := context.Background()
	items, tasks := newFakeItems(), &fakeTasks{}
	tasks.fail = domain.NewUpstream("redis", errors.New("отказ"))
	uc := New(Deps{Items: items, Tasks: tasks})

	id, dup, err := uc.Ingest(ctx, link)
	if err == nil || dup || id != 1 {
		t.Fatalf("id=%d dup=%v err=%v; ждали id=1, dup=false и ошибку", id, dup, err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("отказ очереди должен быть retryable")
	}
	if len(items.saved) != 1 {
		t.Fatalf("карточек %d, ждали 1 — сохранённая карточка не пропала", len(items.saved))
	}

	tasks.fail = nil // очередь ожила
	again, dup, err := uc.Ingest(ctx, link)
	if err != nil || !dup || again != id {
		t.Fatalf("id=%d dup=%v err=%v; ждали ту же карточку с dup=true", again, dup, err)
	}
	if len(items.saved) != 1 || len(tasks.calls) != 1 || tasks.calls[0] != id {
		t.Fatalf("после повтора: карточек %d, задач %v; ждали 1 карточку и 1 задачу с ID %d", len(items.saved), tasks.calls, id)
	}
}

// TestIngestDBDown: поиск дубля упал — ошибка базы возвращается как есть, ничего не создаётся.
func TestIngestDBDown(t *testing.T) {
	items, tasks := newFakeItems(), &fakeTasks{}
	dbErr := domain.NewUpstream("postgres", errors.New("отказ"))
	items.err = dbErr
	uc := New(Deps{Items: items, Tasks: tasks})

	_, dup, err := uc.Ingest(context.Background(), link)
	if !errors.Is(err, dbErr) || dup {
		t.Fatalf("ждали ошибку базы, получили: %v (dup=%v)", err, dup)
	}
	if len(items.saved) != 0 || len(tasks.calls) != 0 {
		t.Fatalf("при отказе базы что-то создано: карточек %d, задач %d", len(items.saved), len(tasks.calls))
	}
}
