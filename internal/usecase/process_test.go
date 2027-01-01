package usecase

// Process на фейковых портах: статья, сценарий, озвучка, повтор задачи, сбой сети.

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	voice    *fakeVoice
	video    *fakeVideo
	covers   *fakeCovers
	assets   *fakeAssets
	blobs    *fakeBlobs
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
		voice:    &fakeVoice{wav: []byte("RIFF-заготовка")},
		video:    &fakeVideo{},
		covers:   &fakeCovers{},
		assets:   &fakeAssets{},
		blobs:    newFakeBlobs(),
		admin:    &fakeAdmin{},
	}
	b.card = makeItem(t, status)
	if err := b.items.Save(context.Background(), b.card); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	b.uc = b.build()
	return b
}

// build собирает конвейер из фейков бокса — удобно, когда тест портит набор портов.
func (b *box) build() *Usecase {
	return New(Deps{
		Items:    b.items,
		Articles: b.articles,
		Scripts:  b.scripts,
		Voice:    b.voice,
		Video:    b.video,
		Covers:   b.covers,
		Assets:   b.assets,
		Blobs:    b.blobs,
		Admin:    b.admin,
	})
}

// withScript кладёт в карточку готовый сценарий и пересохраняет её —
// так выглядит карточка после шага сценария.
func (b *box) withScript(t *testing.T) {
	t.Helper()
	script := goodScript()
	b.card.Script = &script
	if err := b.items.Save(context.Background(), b.card); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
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

// audioCount считает озвучки карточки среди сохранённых файлов.
func (b *box) audioCount() int {
	n := 0
	for _, a := range b.assets.saved {
		if a.Kind == domain.KindAudio && a.ItemID == b.card.ID {
			n++
		}
	}
	return n
}

// hasVideo отвечает, есть ли у карточки запись ролика.
func (b *box) hasVideo() bool {
	for _, a := range b.assets.saved {
		if a.Kind == domain.KindVideo && a.ItemID == b.card.ID {
			return true
		}
	}
	return false
}

// TestProcessNew: новая карточка проходит весь конвейер — статья, сценарий, озвучка,
// ролик: статус awaiting_moderation, у каждой сцены аудио, ролик записан.
func TestProcessNew(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)

	if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, err := b.items.ByID(context.Background(), b.card.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got.Status != domain.StatusAwaitingModeration {
		t.Fatalf("статус %s, ждали awaiting_moderation: ролик собран, дальше решает человек", got.Status)
	}
	if got.Question.Text != "Как работает холодильник" {
		t.Fatalf("текст карточки %q, ждали заголовок статьи", got.Question.Text)
	}
	if got.Script == nil || len(got.Script.Scenes) != 6 {
		t.Fatalf("сценарий не записан в карточку: %+v", got.Script)
	}
	if len(b.voice.got) != 6 {
		t.Fatalf("озвучили %d фраз, ждали 6 — по одной на сцену", len(b.voice.got))
	}
	if b.audioCount() != 6 {
		t.Fatalf("записей аудио %d, ждали 6", b.audioCount())
	}
	if len(b.blobs.files) != 6 {
		t.Fatalf("файлов на складе %d, ждали 6", len(b.blobs.files))
	}
	for no := 1; no <= 6; no++ {
		key := audioKey(b.card.ID, no)
		if _, ok := b.blobs.files[key]; !ok {
			t.Fatalf("на складе нет аудио сцены %d (%s)", no, key)
		}
	}
	if len(b.video.calls) != 1 {
		t.Fatalf("рендер звали %d раз, ждали один", len(b.video.calls))
	}
	call := b.video.calls[0]
	if call.bg == "" || len(call.keys) != 6 || call.keys[0] != audioKey(b.card.ID, 1) {
		t.Fatalf("ролик собрали не из тех кусков (фон не доехал?): %+v", call)
	}
	if len(b.covers.got) != 1 ||
		!strings.HasPrefix(b.covers.got[0], "Нарисуй ") ||
		!strings.Contains(b.covers.got[0], "Как работает холодильник") {
		t.Fatalf("рисовалке ушло не то задание: %q", b.covers.got)
	}
	if !b.hasVideo() {
		t.Fatal("запись ролика не сохранилась")
	}
	if len(b.admin.texts) != 0 {
		t.Fatalf("админу писали зря: %v", b.admin.texts)
	}
}

// audioKey — адрес аудио сцены на складе.
func audioKey(itemID int64, no int) string {
	return fmt.Sprintf("audio/%d/%02d.wav", itemID, no)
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
	b.uc = New(Deps{Items: b.items, Articles: b.articles, Scripts: b.scripts}) // Admin не задан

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
	if len(b.voice.got) != 0 {
		t.Fatal("озвучивать нечего — сценарий не написан")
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

// TestProcessFromScript: карточка со сценарием (после шага сценария) — статью и сценарий
// не трогаем, озвучиваем все сцены.
func TestProcessFromScript(t *testing.T) {
	b := newBox(t, domain.StatusSummarizing, goodArticle(), nil)
	b.withScript(t)

	if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(b.articles.got) != 0 {
		t.Fatal("сценарий уже есть — статью собирать заново не нужно")
	}
	if len(b.scripts.got) != 0 {
		t.Fatal("сценарий уже есть — сценариста звать не нужно")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusAwaitingModeration {
		t.Fatalf("статус %s, ждали awaiting_moderation", got.Status)
	}
	if len(b.voice.got) != 6 || b.audioCount() != 6 {
		t.Fatalf("озвучили %d фраз, записей %d — ждали 6 и 6", len(b.voice.got), b.audioCount())
	}
	if len(b.video.calls) != 1 {
		t.Fatalf("ролик собирали %d раз, ждали один", len(b.video.calls))
	}
}

// TestProcessVoiceRetryable: сайдкар озвучки слёг — ошибка повторяемая, карточка
// остаётся в generating_assets, очередь придёт снова; админу не пишем.
func TestProcessVoiceRetryable(t *testing.T) {
	sidecarDown := domain.NewUpstream("silero", errors.New("отказано в соединении"))
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.voice.err = sidecarDown

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, sidecarDown) {
		t.Fatalf("ждали ошибку озвучки, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("лежащий сайдкар должен быть retryable")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusGeneratingAssets {
		t.Fatalf("статус %s, ждали generating_assets: озвучку повторим", got.Status)
	}
	if got.Script == nil {
		t.Fatal("сценарий написан и не должен потеряться")
	}
	if len(b.video.calls) != 0 {
		t.Fatal("озвучка не прошла — ролик собирать рано")
	}
	if len(b.admin.texts) != 0 {
		t.Fatal("на повторяемый сбой озвучки админу писать не нужно")
	}
}

// TestProcessVoicePermanent: сайдкар отверг фразу навсегда — карточка в failed,
// админ предупреждён.
func TestProcessVoicePermanent(t *testing.T) {
	badText := domain.NewValidation("сайдкар озвучки отклонил запрос: HTTP 400", nil)
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.voice.err = badText

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, badText) {
		t.Fatalf("ждали исходную ошибку, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("брак фразы не ретраится")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessVoiceResume: после сбоя в середине озвучки повтор озвучивает только
// недостающие сцены — готовые не трогаем.
func TestProcessVoiceResume(t *testing.T) {
	b := newBox(t, domain.StatusGeneratingAssets, goodArticle(), nil)
	b.withScript(t)

	// Сцены 1–3 уже озвучены при прошлом заходе.
	for no := 1; no <= 3; no++ {
		asset, err := domain.NewAsset(b.card.ID, domain.KindAudio, no, audioKey(b.card.ID, no))
		if err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
		if err := b.assets.Save(context.Background(), &asset); err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
	}

	if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(b.voice.got) != 3 {
		t.Fatalf("озвучили %d фраз, ждали 3 — сцены 4–6", len(b.voice.got))
	}
	if b.audioCount() != 6 {
		t.Fatalf("записей аудио %d, ждали 6", b.audioCount())
	}
	if len(b.blobs.files) != 3 {
		t.Fatalf("файлов на складе %d, ждали 3 новых", len(b.blobs.files))
	}
	if len(b.video.calls) != 1 {
		t.Fatalf("ролик собирали %d раз, ждали один", len(b.video.calls))
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusAwaitingModeration {
		t.Fatalf("статус %s, ждали awaiting_moderation", got.Status)
	}
}

// TestProcessDoubleTask: двойная задача по карточке безвредна — вторая ничего
// не переделывает: статья, сценарий и сцены не повторяются.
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
	if got.Status != domain.StatusAwaitingModeration || got.Question.Text != "Как работает холодильник" {
		t.Fatalf("после двойной задачи карточка: статус %s, текст %q", got.Status, got.Question.Text)
	}
	if got.Script == nil || len(got.Script.Scenes) != 6 {
		t.Fatalf("сценарий не записан: %+v", got.Script)
	}
	if len(b.articles.got) != 1 || len(b.scripts.got) != 1 {
		t.Fatalf("статью собирали %d раз, сценарий писали %d — ждали по одному",
			len(b.articles.got), len(b.scripts.got))
	}
	if len(b.voice.got) != 6 || b.audioCount() != 6 {
		t.Fatalf("озвучили %d фраз, записей %d — двойная задача не должна дублировать",
			len(b.voice.got), b.audioCount())
	}
	if len(b.video.calls) != 1 {
		t.Fatalf("ролик собирали %d раз — двойная задача не должна дублировать", len(b.video.calls))
	}
}

// TestProcessVoiceNotConfigured: озвучка не подключена — карточка честно падает
// с понятной причиной, админ предупреждён.
func TestProcessVoiceNotConfigured(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	// Порт Voice не подключаем вовсе — как воркер без VOICE_URL.
	b.uc = New(Deps{
		Items:    b.items,
		Articles: b.articles,
		Scripts:  b.scripts,
		Assets:   b.assets,
		Blobs:    b.blobs,
		Admin:    b.admin,
	})

	err := b.uc.Process(context.Background(), b.card.ID)
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessVideoRetryable: ffmpeg споткнулся — очередь повторит; карточка остаётся
// в generating_assets, ролик не записан, админу не пишем.
func TestProcessVideoRetryable(t *testing.T) {
	encodeDown := domain.NewUpstream("ffmpeg", errors.New("кодек не отвечает"))
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.video.err = encodeDown

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, encodeDown) {
		t.Fatalf("ждали ошибку рендера, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("сбой ffmpeg должен быть retryable")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusGeneratingAssets {
		t.Fatalf("статус %s, ждали generating_assets: ролик повторим", got.Status)
	}
	if b.hasVideo() {
		t.Fatal("ролик не должен был записаться")
	}
	if len(b.admin.texts) != 0 {
		t.Fatal("на повторяемый сбой рендера админу писать не нужно")
	}
}

// TestProcessVideoPermanent: рендер отверг сцены навсегда — карточка в failed,
// админ предупреждён.
func TestProcessVideoPermanent(t *testing.T) {
	bad := domain.NewValidation("аудио 5 штук на 6 сцен — не сходится", nil)
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.video.err = bad

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, bad) {
		t.Fatalf("ждали исходную ошибку, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("несходка сцен не повторяется")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessVideoDoneAfterCrash: ролик собран, но смена статуса не успела —
// повтор не рендерит заново, только до-переводит карточку на премодерацию.
func TestProcessVideoDoneAfterCrash(t *testing.T) {
	b := newBox(t, domain.StatusGeneratingAssets, goodArticle(), nil)
	b.withScript(t)
	ctx := context.Background()

	// Озвучка и ролик от прошлого захода.
	for no := 1; no <= 6; no++ {
		asset, err := domain.NewAsset(b.card.ID, domain.KindAudio, no, audioKey(b.card.ID, no))
		if err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
		if err := b.assets.Save(ctx, &asset); err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
	}
	videoAsset, err := domain.NewAsset(b.card.ID, domain.KindVideo, 0, "video/старый.mp4")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := b.assets.Save(ctx, &videoAsset); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	if err := b.uc.Process(ctx, b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(b.video.calls) != 0 {
		t.Fatal("ролик уже собран — рендерить заново не нужно")
	}
	if len(b.voice.got) != 0 {
		t.Fatal("сцены уже озвучены — голос не нужен")
	}
	got, _ := b.items.ByID(ctx, b.card.ID)
	if got.Status != domain.StatusAwaitingModeration {
		t.Fatalf("статус %s, ждали awaiting_moderation — повтор только до-переводит", got.Status)
	}
}

// TestProcessCoverRetryable: нейронка споткнулась — очередь повторит; карточка
// остаётся в generating_assets, админу не пишем.
func TestProcessCoverRetryable(t *testing.T) {
	neuralDown := domain.NewUpstream("gigachat", errors.New("шлюз ответил 502"))
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.covers.err = neuralDown

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, neuralDown) {
		t.Fatalf("ждали ошибку рисовалки, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("сбой нейронки должен быть retryable")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusGeneratingAssets {
		t.Fatalf("статус %s, ждали generating_assets: фон повторим", got.Status)
	}
	if len(b.video.calls) != 0 {
		t.Fatal("фон не готов — ролик собирать рано")
	}
	if len(b.admin.texts) != 0 {
		t.Fatal("на повторяемый сбой нейронки админу писать не нужно")
	}
}

// TestProcessCoverPermanent: тематический фильтр нейронки — карточка в failed,
// админ предупреждён.
func TestProcessCoverPermanent(t *testing.T) {
	blocked := domain.NewValidation("GigaChat отклонил задание по темам (blacklist)", nil)
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.covers.err = blocked

	err := b.uc.Process(context.Background(), b.card.ID)
	if !errors.Is(err, blocked) {
		t.Fatalf("ждали исходную ошибку, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("блокировка тем не повторяется")
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusFailed {
		t.Fatalf("статус %s, ждали failed", got.Status)
	}
	if len(b.admin.texts) != 1 {
		t.Fatalf("админу написали %d раз, ждали один", len(b.admin.texts))
	}
}

// TestProcessNoCover: рисовалка не настроена — ролик собирается с пустым фоном,
// рендер берёт свой градиент. Порт Covers не подключаем вовсе (не nil-фейк!).
func TestProcessNoCover(t *testing.T) {
	b := newBox(t, domain.StatusNew, goodArticle(), nil)
	b.uc = New(Deps{
		Items:    b.items,
		Articles: b.articles,
		Scripts:  b.scripts,
		Voice:    b.voice,
		Video:    b.video,
		Assets:   b.assets,
		Blobs:    b.blobs,
		Admin:    b.admin,
	})

	if err := b.uc.Process(context.Background(), b.card.ID); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(b.video.calls) != 1 || b.video.calls[0].bg != "" {
		t.Fatalf("без рисовалки фон должен быть пустым: %+v", b.video.calls)
	}
	got, _ := b.items.ByID(context.Background(), b.card.ID)
	if got.Status != domain.StatusAwaitingModeration {
		t.Fatalf("статус %s, ждали awaiting_moderation", got.Status)
	}
}
