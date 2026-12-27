package usecase

// Process на фейковых портах: статья, мусорный сайт, сбой сети, двойная задача.

import (
	"context"
	"errors"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

const src = "https://habr.com/ru/articles/1/"

// makeItem — карточка в статусе new со ссылкой-источником.
func makeItem(t *testing.T, status domain.ItemStatus) *domain.Item {
	t.Helper()
	item, err := domain.NewItem(domain.Question{Text: src})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	item.SourceURL = src
	item.Status = status
	return item
}

// box — собранный конвейер на фейках; card — карточка, уже лежащая в хранилище.
type box struct {
	uc       *Usecase
	items    *fakeItems
	articles *fakeArticles
	scripts  *fakeScripts
	admin    *fakeAdmin
	card     *domain.Item
}

// newBox кладёт карточку в хранилище и собирает конвейер.
func newBox(t *testing.T, status domain.ItemStatus, article domain.Article, fetchErr error) *box {
	t.Helper()
	b := &box{
		items:    newFakeItems(),
		articles: &fakeArticles{art: article, err: fetchErr},
		scripts:  &fakeScripts{script: goodScript()},
		admin:    &fakeAdmin{},
	}
	b.card = makeItem(t, status)
	if err := b.items.Save(context.Background(), b.card); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	b.uc = New(Deps{Items: b.items, Articles: b.articles, Scripts: b.scripts, Admin: b.admin})
	return b
}

// goodArticle — статья, которую «возвращает» фейковый сборщик.
func goodArticle() domain.Article {
	return domain.Article{SourceURL: src, Title: "Как работает холодильник", Body: "Текст статьи.", License: "author", Language: "ru"}
}

// goodScript — история из шести сцен, которую «пишет» фейковый сценарист.
func goodScript() domain.Script {
	scenes := make([]domain.Scene, 6)
	for i := range scenes {
		scenes[i] = domain.Scene{No: i + 1, Text: "фраза", Keyword: "слово"}
	}
	script, err := domain.NewScript(scenes)
	if err != nil {
		panic(err) // тестовая заготовка обязана быть валидной
	}
	return script
}

// TestProcessNew: новая карточка проходит сбор статьи и сценарий: статус summarizing,
// заголовок в тексте, сценарий записан в карточку, админу не пишем.
func TestProcessNew(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)

	if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, err := b.items.ByID(context.Background(), b.card.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got.Status != domain.StatusSummarizing {
		t.Fatalf("статус %s, ждали summarizing", got.Status)
	}
	if got.Question.Text != "Как работает холодильник" {
		t.Fatalf("текст карточки %q, ждали заголовок статьи", got.Question.Text)
	}
	if got.Script == nil || len(got.Script.Scenes) != 6 {
		t.Fatalf("сценарий не записан в карточку: %+v", got.Script)
	}
	if len(b.articles.got) != 1 || b.articles.got[0] != src {
		t.Fatalf("сборщика звали не по ссылке карточки: %v", b.articles.got)
	}
	if len(b.scripts.got) != 1 || b.scripts.got[0].Title != "Как работает холодильник" {
		t.Fatalf("сценаристу ушла не та статья: %+v", b.scripts.got)
	}
	if len(b.admin.texts) != 0 {
		t.Fatalf("админу писали зря: %v", b.admin.texts)
	}
}

// TestProcessSkipDone: карточка вне рабочей зоны — задача считается выполненной без работы.
func TestProcessSkipDone(t *testing.T) {
	for _, status := range []domain.ItemStatus{
		domain.StatusAwaitingModeration,
		domain.StatusApproved,
		domain.StatusPublished,
		domain.StatusRejected,
		domain.StatusFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			b := newBox(t, status, goodArticle(), nil)

			if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
				t.Fatalf("не ждал ошибку: %v", err)
			}
			if len(b.articles.got) != 0 || len(b.admin.texts) != 0 {
				t.Fatal("карточку вне рабочей зоны трогать не нужно")
			}
			if b.card.Status != status {
				t.Fatalf("статус изменился: %s → %s", status, b.card.Status)
			}
		})
	}
}

// TestProcessRetryable: сайт сломался — ошибка возвращается, карточка остаётся в работе,
// очередь повторит задачу; админу не пишем.
func TestProcessRetryable(t *testing.T) {
	netDown := domain.NewUpstream("habr", errors.New("таймаут"))
	b := newBox(t, domain.StatusNew, domain.Article{}, netDown)

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, netDown) {
		t.Fatalf("ждали ошибку сети, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("сбой сайта должен быть retryable")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusExtracting {
		t.Fatalf("статус %s, ждали extracting: карточка в работе, задача придёт снова", got.Status)
	}
	if len(b.admin.texts) != 0 {
		t.Fatal("на повторяемый сбой админу писать не нужно")
	}
}

// TestProcessPermanent: сайт не поддерживается — карточка в failed, админ предупреждён,
// ошибка неповторяемая (очередь задачу не вернёт).
func TestProcessPermanent(t *testing.T) {
	badSite := domain.NewValidation("сайт не поддерживается: example.com", nil)
	b := newBox(t, domain.StatusNew, domain.Article{}, badSite)

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, badSite) {
		t.Fatalf("ждали исходную ошибку, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("чужой сайт — не повторяем")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessNoAdmin: админ не подключен — сбой помечает карточку и не падает.
func TestProcessNoAdmin(t *testing.T) {
	b := newBox(t, domain.StatusNew, domain.Article{}, domain.NewValidation("сайт не поддерживается", nil))
	b.uc = New(Deps{Items: b.items, Articles: b.articles}) // Admin не задан

	err := b.uc.Process(context.Background(), b.card.ID)
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
}

// TestProcessNoURL: карточка без ссылки — необрабатываемая, помечается failed.
func TestProcessNoURL(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.card.SourceURL = ""
	if err := b.items.Save(context.Background(), b.card); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	if err := b.uc.Process(context.Background(), b.card.ID); err == nil {
		t.Fatal("карточка без ссылки должна падать")
	}
	if len(b.articles.got) != 0 {
		t.Fatal("сборщика звали без ссылки")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
}

// TestProcessMissing: карточки нет — ошибка возвращается как есть, повторять нечего.
func TestProcessMissing(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)

	err := b.uc.Process(context.Background(), 999999)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("несуществующую карточку повторять не нужно")
	}
}

// TestProcessScriptRetryable: ИИ ответил браком — очередь повторит; карточка остаётся
// в summarizing и не помечается failed.
func TestProcessScriptRetryable(t *testing.T) {
	aiFlaked := domain.NewValidation("GigaChat вернул 4 сцены, нужно 6–10", domain.ErrBadScript)
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.scripts.err = aiFlaked

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, domain.ErrBadScript) {
		t.Fatalf("ждали брак сценария, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("брак ИИ должен быть retryable")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusSummarizing {
		t.Fatalf("статус %s, ждали summarizing: сценарий повторим", got.Status)
	}
	if got.Script != nil {
		t.Fatal("битый сценарий не должен был записаться")
	}
	if len(b.admin.texts) != 0 {
		t.Fatal("на повторяемый брак ИИ админу писать не нужно")
	}
}

// TestProcessScriptPermanent: ключ ИИ не принят — карточка в failed, админ предупреждён.
func TestProcessScriptPermanent(t *testing.T) {
	badKey := domain.NewValidation("GigaChat не принял авторизационный ключ (HTTP 401)", nil)
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.scripts.err = badKey

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, badKey) {
		t.Fatalf("ждали исходную ошибку, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("битый ключ не ретраится")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessDoubleTask: двойная задача по карточке безопасна — обе проходят конвейер,
// карточка остаётся целой в summarizing с одним сценарием.
func TestProcessDoubleTask(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	ctx := context.Background()

	if err := b.uc.Process(ctx, b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := b.uc.Process(ctx, b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, _ := b.items.ByID(ctx, b.card.ID)
	if got.Status != domain.StatusSummarizing || got.Question.Text != "Как работает холодильник" {
		t.Fatalf("после двойной задачи карточка: статус %s, текст %q", got.Status, got.Question.Text)
	}
	if got.Script == nil || len(got.Script.Scenes) != 6 {
		t.Fatalf("сценарий не записан: %+v", got.Script)
	}
	if len(b.scripts.got) != 2 {
		t.Fatalf("сценариста звали %d раз, ждали 2 — обе задачи отработали", len(b.scripts.got))
	}
}
