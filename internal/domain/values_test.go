package domain

// Быстрые проверки value-объектов и правил премодерации/публикации.

import (
	"errors"
	"testing"
	"time"
)

// TestNewQuestion: пустые и пробельные вопросы не проходят, чистый вопрос обрезается.
func TestNewQuestion(t *testing.T) {
	if _, err := NewQuestion("   "); !errors.Is(err, ErrEmptyQuestion) {
		t.Fatalf("ждали ErrEmptyQuestion, получили: %v", err)
	}
	q, err := NewQuestion("  почему небо синее? ")
	if err != nil || q.Text != "почему небо синее?" {
		t.Fatalf("q = %+v, err = %v", q, err)
	}
}

// TestNewScript: пустой сюжет и битая нумерация не проходят, честный сюжет проходит.
func TestNewScript(t *testing.T) {
	if _, err := NewScript(nil); !errors.Is(err, ErrEmptyAIResult) {
		t.Fatalf("ждали ErrEmptyAIResult, получили: %v", err)
	}
	bad := []Scene{{No: 1, Text: "а", Keyword: "небо"}, {No: 3, Text: "б", Keyword: "свет"}}
	if _, err := NewScript(bad); !errors.Is(err, ErrBadScript) {
		t.Fatalf("ждали ErrBadScript, получили: %v", err)
	}
	good := []Scene{{No: 1, Text: "а", Keyword: "небо"}, {No: 2, Text: "б", Keyword: "свет"}}
	s, err := NewScript(good)
	if err != nil || len(s.Scenes) != 2 {
		t.Fatalf("s = %+v, err = %v", s, err)
	}
}

// TestScriptNeedsKeyword: сцена без ключевого слова — ErrBadScript, и такой ошибке нужен ретрай.
func TestScriptNeedsKeyword(t *testing.T) {
	noKeyword := []Scene{{No: 1, Text: "а", Keyword: "   "}}
	_, err := NewScript(noKeyword)
	if !errors.Is(err, ErrBadScript) {
		t.Fatalf("ждали ErrBadScript, получили: %v", err)
	}
	if !IsRetryable(err) {
		t.Fatal("сцена без ключевого слова должна быть retryable — запрос к ИИ повторим")
	}
}

// TestAssetChecks: неизвестный вид, отрицательный номер и пустой адрес не проходят,
// честный файл проходит.
func TestAssetChecks(t *testing.T) {
	if _, err := NewAsset(1, "стена", 0, "key"); err == nil {
		t.Fatal("ждали ошибку на неизвестном виде")
	}
	if _, err := NewAsset(1, KindCover, -1, "items/1/cover.png"); err == nil {
		t.Fatal("ждали ошибку на отрицательном номере сцены")
	}
	if _, err := NewAsset(1, KindCover, 0, " "); err == nil {
		t.Fatal("ждали ошибку на пустом адресе")
	}
	a, err := NewAsset(1, KindAudio, 2, "audio/1/02.wav")
	if err != nil || a.ItemID != 1 || a.No != 2 || a.BlobKey != "audio/1/02.wav" {
		t.Fatalf("a = %+v, err = %v", a, err)
	}
}

// TestModerationDecide: повторный клик безвреден, смену вердикта домен запрещает.
func TestModerationDecide(t *testing.T) {
	m := NewModeration(7)
	if err := m.Decide(ModerationApproved, "admin", "ок"); err != nil {
		t.Fatalf("не ждали ошибки: %v", err)
	}
	if err := m.Decide(ModerationApproved, "admin", "ок"); err != nil {
		t.Fatalf("повторный клик должен быть безвреден: %v", err)
	}
	if err := m.Decide(ModerationRejected, "admin", "нет"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("смену вердикта ждали запрещённой, получили: %v", err)
	}
	if m.Status != ModerationApproved {
		t.Fatalf("вердикт испорчен: %s", m.Status)
	}
}

// TestPublicationDone: повторная публикация даёт ErrAlreadyPublished и не дублирует.
func TestPublicationDone(t *testing.T) {
	p, err := NewPublication(7, PlatformTelegram)
	if err != nil {
		t.Fatalf("не ждали ошибки: %v", err)
	}
	if _, err := NewPublication(7, "почта"); err == nil {
		t.Fatal("ждали ошибку на неизвестной площадке")
	}
	if err := p.Done("https://t.me/x/1", time.Now()); err != nil {
		t.Fatalf("не ждали ошибки: %v", err)
	}
	if err := p.Done("https://t.me/x/2", time.Now()); !errors.Is(err, ErrAlreadyPublished) {
		t.Fatalf("ждали ErrAlreadyPublished, получили: %v", err)
	}
}
