package postgres

// Тесты файлов-деталей карточки на настоящем Postgres (make test-storage):
// тестовая схема bot_test, данные разработки не трогаются.

import (
	"context"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

// TestAssetsRoundtrip: файлы карточки пишутся и читаются; повторная запись той же
// сцены обновляет строку, а не плодит дубликат; чужой карточки — пусто, не ошибка.
func TestAssetsRoundtrip(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	items := NewItems(pool)
	assets := NewAssets(pool)

	item, err := domain.NewItem(domain.Question{Text: "история холодильника"})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := items.Save(ctx, item); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	audio, err := domain.NewAsset(item.ID, domain.KindAudio, 1, "audio/1/01.wav")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := assets.Save(ctx, &audio); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	// Дубль задачи: та же сцена с новым адресом — строка обновляется, ID не меняется.
	redo, err := domain.NewAsset(item.ID, domain.KindAudio, 1, "audio/1/01-новый.wav")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := assets.Save(ctx, &redo); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if redo.ID != audio.ID {
		t.Fatalf("дубль завёл новую строку: был ID %d, стал %d", audio.ID, redo.ID)
	}

	cover, err := domain.NewAsset(item.ID, domain.KindCover, 0, "cover/1.png")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if err := assets.Save(ctx, &cover); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	got, err := assets.ByItem(ctx, item.ID)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("файлов %d, ждали 2 — дубль не должен плодить записи", len(got))
	}
	// Обложка (номер 0) впереди, озвучка следом — порядок по номеру сцены.
	if got[0].Kind != domain.KindCover || got[1].Kind != domain.KindAudio {
		t.Fatalf("порядок файлов сломан: %+v", got)
	}
	if got[1].BlobKey != "audio/1/01-новый.wav" || got[1].No != 1 {
		t.Fatalf("озвучка читается не той: %+v", got[1])
	}

	// Чужой карточки файлов нет — пусто, но не ошибка.
	empty, err := assets.ByItem(ctx, 999999)
	if err != nil || len(empty) != 0 {
		t.Fatalf("чужая карточка: файлы %+v, ошибка %v", empty, err)
	}
}
