package postgres

// Хранилище карточек на настоящем Postgres (make test-storage), в отдельной схеме bot_test:
// данные разработки не трогаются. Без TEST_DATABASE_DSN тесты с базой пропускаются.

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/microcontent-lab/bot/internal/domain"
)

// testSchema — схема, где тесты создают и сносят таблицы.
const testSchema = "bot_test"

// testPool открывает пул в пустой тестовой схеме: пересоздаёт её, данные разработки не трогает.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_DSN")
	if base == "" {
		t.Skip("TEST_DATABASE_DSN не задан — тестам хранилища нужен Postgres из compose: make test-storage")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("TEST_DATABASE_DSN не разбирается как адрес: %v", err)
	}
	q := u.Query()
	q.Set("search_path", testSchema)
	u.RawQuery = q.Encode()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("не могу открыть пул: %v", err)
	}
	t.Cleanup(pool.Close)

	// Чистый лист: схему от прошлого запуска сносим и создаём заново.
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+testSchema+" CASCADE"); err != nil {
		t.Fatalf("не могу снести старую схему %s: %v", testSchema, err)
	}
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+testSchema); err != nil {
		t.Fatalf("не могу создать схему %s: %v", testSchema, err)
	}
	return pool
}

// migrated открывает пул с применёнными миграциями — готовые таблицы.
func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testPool(t)
	if _, err := MigrateUp(context.Background(), pool); err != nil {
		t.Fatalf("миграции не применились: %v", err)
	}
	return pool
}

// sameMoment сверяет время с точностью до микросекунды: столько хранит Postgres,
// а time.Now на Windows точнее — побайтно цифры не совпадут.
func sameMoment(a, b time.Time) bool {
	d := a.Sub(b)
	return d > -time.Microsecond && d < time.Microsecond
}

// TestItemsSaveNew: новая карточка получает ID и читается обратно с теми же полями.
func TestItemsSaveNew(t *testing.T) {
	ctx := context.Background()
	items := NewItems(migrated(t))

	item, err := domain.NewItem(domain.Question{Text: "почему небо синее?"})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	item.SourceURL = "https://ru.wikipedia.org/wiki/Небо"
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if item.ID == 0 {
		t.Fatal("после Save у карточки должен появиться ID")
	}

	got, err := items.ByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got.Question.Text != item.Question.Text || got.SourceURL != item.SourceURL ||
		got.Status != domain.StatusNew || !sameMoment(got.CreatedAt, item.CreatedAt) {
		t.Fatalf("прочитали другую карточку: %+v", got)
	}
}

// TestItemsSaveUpdate: изменения карточки сохраняются, время создания не меняется.
func TestItemsSaveUpdate(t *testing.T) {
	ctx := context.Background()
	items := NewItems(migrated(t))

	item, err := domain.NewItem(domain.Question{Text: "как работает холодильник"})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := item.Move(domain.StatusExtracting); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	item.SourceURL = "https://habr.com/ru/articles/1/"
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	got, err := items.ByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got.Status != domain.StatusExtracting || got.SourceURL != item.SourceURL {
		t.Fatalf("изменения не сохранились: %+v", got)
	}
	if got.UpdatedAt.Before(got.CreatedAt) {
		t.Fatalf("время изменения не может быть раньше времени создания: создано %v, изменено %v", got.CreatedAt, got.UpdatedAt)
	}
}

// TestItemsMissing: несуществующая карточка даёт ErrNotFound при чтении и при обновлении.
func TestItemsMissing(t *testing.T) {
	ctx := context.Background()
	items := NewItems(migrated(t))

	if _, err := items.ByID(ctx, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound при чтении, получили: %v", err)
	}
	ghost := &domain.Item{ID: 999999, Question: domain.Question{Text: "призрак"}, Status: domain.StatusNew}
	if err := items.Save(ctx, ghost); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound при обновлении, получили: %v", err)
	}
}

// TestItemsDeadDB: недоступная база даёт UpstreamError — такую ошибку можно повторить.
// Базы на этом порту нет, подключение отклоняется сразу.
func TestItemsDeadDB(t *testing.T) {
	const dead = "postgres://bot:bot@127.0.0.1:59999/bot?sslmode=disable&connect_timeout=2"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if pool, err := NewPool(ctx, dead); err == nil {
		pool.Close()
		t.Fatal("несуществующая база должна давать ошибку при подключении")
	}
	pool, err := pgxpool.New(ctx, dead)
	if err != nil {
		t.Fatalf("не могу настроить пул: %v", err)
	}
	defer pool.Close()

	item := &domain.Item{Question: domain.Question{Text: "а"}, Status: domain.StatusNew}
	err = NewItems(pool).Save(ctx, item)
	var up *domain.UpstreamError
	if !errors.As(err, &up) {
		t.Fatalf("ждали UpstreamError, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("ошибка базы должна быть retryable")
	}
}

// TestItemsScriptRoundtrip: сценарий записывается в карточку и читается обратно без потерь.
func TestItemsScriptRoundtrip(t *testing.T) {
	ctx := context.Background()
	items := NewItems(migrated(t))

	item, err := domain.NewItem(domain.Question{Text: "сценарий"})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	scenes := []domain.Scene{
		{No: 1, Text: "Всё началось с вопроса.", Keyword: "вопрос"},
		{No: 2, Text: "Потом появился ответ.", Keyword: "ответ"},
	}
	script, err := domain.NewScript(scenes)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	item.Script = &script
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	got, err := items.ByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got.Script == nil || len(got.Script.Scenes) != 2 {
		t.Fatalf("сценарий не прочитался: %+v", got.Script)
	}
	if got.Script.Scenes[0].Text != "Всё началось с вопроса." || got.Script.Scenes[1].Keyword != "ответ" {
		t.Fatalf("сценарий читается с потерями: %+v", got.Script.Scenes)
	}
}

// TestItemsBySourceURL: карточка находится по ссылке-источнику; чужой ссылки нет — ErrNotFound.
func TestItemsBySourceURL(t *testing.T) {
	ctx := context.Background()
	items := NewItems(migrated(t))

	const link = "https://habr.com/ru/articles/1/"
	item, err := domain.NewItem(domain.Question{Text: link})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	item.SourceURL = link
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	got, err := items.BySourceURL(ctx, link)
	if err != nil || got.ID != item.ID {
		t.Fatalf("по ссылке нашли %+v, ошибка: %v", got, err)
	}
	if _, err := items.BySourceURL(ctx, "https://habr.com/ru/articles/2/"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound по чужой ссылке, получили: %v", err)
	}
}
