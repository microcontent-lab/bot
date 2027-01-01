package usecase

// Фейковые порты для тестов ядра без базы, сети и Telegram.

import (
	"context"
	"fmt"

	"github.com/microcontent-lab/bot/internal/domain"
)

// fakeItems — хранилище карточек в памяти.
type fakeItems struct {
	byURL map[string]*domain.Item
	byID  map[int64]*domain.Item
	saved []*domain.Item
	err   error // если задана, любой поиск падает этой ошибкой
}

// newFakeItems даёт пустое хранилище.
func newFakeItems() *fakeItems {
	return &fakeItems{byURL: map[string]*domain.Item{}, byID: map[int64]*domain.Item{}}
}

// Save подкладывает ID и запоминает карточку.
func (f *fakeItems) Save(_ context.Context, item *domain.Item) error {
	if item.ID == 0 {
		item.ID = int64(len(f.saved) + 1)
	}
	cp := *item
	f.saved = append(f.saved, &cp)
	f.byURL[item.SourceURL] = &cp
	f.byID[item.ID] = &cp
	return nil
}

// ByID возвращает карточку по ID; такой нет — domain.ErrNotFound.
func (f *fakeItems) ByID(_ context.Context, id int64) (*domain.Item, error) {
	if f.err != nil {
		return nil, f.err
	}
	item, ok := f.byID[id]
	if !ok {
		return nil, fmt.Errorf("карточка %d: %w", id, domain.ErrNotFound)
	}
	return item, nil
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

// fakeArticles — сборщик статей в памяти: помнит ссылки и возвращает заготовку.
type fakeArticles struct {
	got []string
	art domain.Article
	err error // если задана, сбор падает этой ошибкой
}

// Fetch помнит ссылку и возвращает статью или заготовленную ошибку.
func (f *fakeArticles) Fetch(_ context.Context, url string) (domain.Article, error) {
	f.got = append(f.got, url)
	if f.err != nil {
		return domain.Article{}, f.err
	}
	return f.art, nil
}

// fakeScripts — сценарист в памяти: помнит статьи и возвращает заготовку.
type fakeScripts struct {
	got    []domain.Article
	script domain.Script
	err    error // если задана, сценарий падает этой ошибкой
}

// Write помнит статью и возвращает сценарий или заготовленную ошибку.
func (f *fakeScripts) Write(_ context.Context, a domain.Article) (domain.Script, error) {
	f.got = append(f.got, a)
	if f.err != nil {
		return domain.Script{}, f.err
	}
	return f.script, nil
}

// fakeVoice — озвучка в памяти: помнит фразы и возвращает заготовку.
type fakeVoice struct {
	got []string
	wav []byte
	err error // если задана, любая фраза падает этой ошибкой
}

// Speak помнит фразу и возвращает аудио или заготовленную ошибку.
func (f *fakeVoice) Speak(_ context.Context, text string) ([]byte, error) {
	f.got = append(f.got, text)
	if f.err != nil {
		return nil, f.err
	}
	return f.wav, nil
}

// fakeVideo — сборка ролика в памяти: помнит вызовы и возвращает заготовку.
type fakeVideo struct {
	calls []videoCall
	err   error // если задана, рендер падает этой ошибкой
}

// videoCall — один вызов рендера: фон и адреса аудио по сценам.
type videoCall struct {
	bg   string
	keys []string
}

// Render помнит вызов и возвращает ключ ролика или заготовленную ошибку.
func (f *fakeVideo) Render(_ context.Context, _ domain.Script, bgKey string, audioKeys []string) (string, error) {
	f.calls = append(f.calls, videoCall{bg: bgKey, keys: audioKeys})
	if f.err != nil {
		return "", f.err
	}
	return fmt.Sprintf("video/%d.mp4", len(f.calls)), nil
}

// fakeAssets — файлы карточек в памяти: дубль (карточка, вид, номер) обновляет запись.
type fakeAssets struct {
	saved []domain.Asset
}

// Save запоминает файл; повтор той же сцены обновляет запись, как в базе.
func (f *fakeAssets) Save(_ context.Context, asset *domain.Asset) error {
	for i, a := range f.saved {
		if a.ItemID == asset.ItemID && a.Kind == asset.Kind && a.No == asset.No {
			f.saved[i] = *asset
			return nil
		}
	}
	f.saved = append(f.saved, *asset)
	return nil
}

// ByItem возвращает все файлы карточки.
func (f *fakeAssets) ByItem(_ context.Context, itemID int64) ([]domain.Asset, error) {
	var out []domain.Asset
	for _, a := range f.saved {
		if a.ItemID == itemID {
			out = append(out, a)
		}
	}
	return out, nil
}

// fakeBlobs — склад файлов в памяти.
type fakeBlobs struct {
	files map[string][]byte
}

// newFakeBlobs даёт пустой склад.
func newFakeBlobs() *fakeBlobs {
	return &fakeBlobs{files: map[string][]byte{}}
}

// Put запоминает файл под ключом.
func (f *fakeBlobs) Put(_ context.Context, key string, data []byte, _ string) error {
	f.files[key] = append([]byte(nil), data...)
	return nil
}

// Get возвращает файл по ключу; такого нет — domain.ErrNotFound.
func (f *fakeBlobs) Get(_ context.Context, key string) ([]byte, error) {
	data, ok := f.files[key]
	if !ok {
		return nil, fmt.Errorf("файл %s: %w", key, domain.ErrNotFound)
	}
	return append([]byte(nil), data...), nil
}

// Remove забывает файл по ключу; отсутствующий ключ не ошибка.
func (f *fakeBlobs) Remove(_ context.Context, key string) error {
	delete(f.files, key)
	return nil
}

// fakeCovers — рисовалка в памяти: помнит задания и возвращает заготовку.
type fakeCovers struct {
	got []string
	key string
	err error // если задана, рисование падает этой ошибкой
}

// Cover помнит задание и возвращает адрес картинки или заготовленную ошибку.
func (f *fakeCovers) Cover(_ context.Context, prompt domain.ImagePrompt) (domain.Image, error) {
	f.got = append(f.got, prompt.Text)
	if f.err != nil {
		return domain.Image{}, f.err
	}
	if f.key == "" {
		f.key = fmt.Sprintf("cover/%d.jpg", len(f.got))
	}
	return domain.Image{BlobKey: f.key}, nil
}

// fakeAdmin — админ-уведомления в памяти.
type fakeAdmin struct {
	texts []string
}

// Notify запоминает текст сообщения.
func (f *fakeAdmin) Notify(_ context.Context, text string) error {
	f.texts = append(f.texts, text)
	return nil
}
