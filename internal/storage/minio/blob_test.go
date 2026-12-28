package minio

// Тесты склада на настоящем MinIO из compose (make test-blob). Без TEST_MINIO_ENDPOINT
// тесты пропускаются. Корзина своя (bot-test): данные разработки не трогаются.

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/minio/minio-go/v7"

	"github.com/microcontent-lab/bot/internal/domain"
)

// orEnv возвращает значение переменной или значение по умолчанию.
func orEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// testBlobs поднимает склад в тестовой корзине и чистит её перед запуском.
func testBlobs(t *testing.T) *Blobs {
	t.Helper()
	endpoint := os.Getenv("TEST_MINIO_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_MINIO_ENDPOINT не задан — тестам склада нужен MinIO из compose: make test-blob")
	}
	b, err := NewBlobs(endpoint,
		orEnv("TEST_MINIO_ACCESS_KEY", "minioadmin"),
		orEnv("TEST_MINIO_SECRET_KEY", "minioadmin"),
		"bot-test")
	if err != nil {
		t.Fatalf("не могу подключиться к MinIO: %v", err)
	}

	// Чистый лист: файлы прошлого запуска сносим.
	ctx := context.Background()
	ch := make(chan minio.ObjectInfo, 64)
	go func() {
		for obj := range b.cli.ListObjects(ctx, b.bucket, minio.ListObjectsOptions{Recursive: true}) {
			ch <- obj
		}
		close(ch)
	}()
	for err := range b.cli.RemoveObjects(ctx, b.bucket, ch, minio.RemoveObjectsOptions{}) {
		t.Logf("чистка корзины: %v", err)
	}
	return b
}

// TestBlobsRoundtrip: файл кладётся, читается без потерь, перезаписывается и удаляется.
func TestBlobsRoundtrip(t *testing.T) {
	b := testBlobs(t)
	ctx := context.Background()

	if err := b.Put(ctx, "audio/1/01.wav", []byte("первый дубль"), "audio/wav"); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, err := b.Get(ctx, "audio/1/01.wav")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if string(got) != "первый дубль" {
		t.Fatalf("файл читается с потерями: %q", got)
	}

	// Перезапись того же ключа: новый дубль затирает старый.
	if err := b.Put(ctx, "audio/1/01.wav", []byte("второй дубль"), "audio/wav"); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	got, err = b.Get(ctx, "audio/1/01.wav")
	if err != nil || string(got) != "второй дубль" {
		t.Fatalf("после перезаписи файл должен быть новым: %q, ошибка %v", got, err)
	}

	if err := b.Remove(ctx, "audio/1/01.wav"); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if _, err := b.Get(ctx, "audio/1/01.wav"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound после удаления, получили: %v", err)
	}
}

// TestBlobsMissing: чужого файла на складе нет — domain.ErrNotFound, не ошибка склада.
func TestBlobsMissing(t *testing.T) {
	b := testBlobs(t)

	_, err := b.Get(context.Background(), "audio/999/01.wav")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ждали ErrNotFound, получили: %v", err)
	}
	if domain.IsRetryable(err) {
		t.Fatal("отсутствие файла повторять не нужно")
	}
}
