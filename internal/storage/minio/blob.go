package minio

// СЛОЙ: storage. ЗАДАЧА: шаг 14 (feat/voice).
// ОТВЕТСТВЕННОСТЬ: BlobStorage — Put/Get/Remove файлов в MinIO (аудио сцен, позже картинки и ролики).
// РЕАЛИЗУЕТ ПОРТ: BlobStorage (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: bytes, context, errors, fmt, io, minio-go/v7, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: отсутствие объекта → domain.ErrNotFound; ошибка склада — UpstreamError
// (попытку можно повторить).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/microcontent-lab/bot/internal/domain"
)

// maxBlob — предел файла при чтении: аудио сцены весит сотни килобайт, ролики позже.
// Без предела злой ответ склада заполнил бы память.
const maxBlob = 1 << 30 // 1 ГБ

// Blobs — склад файлов на MinIO.
type Blobs struct {
	cli    *minio.Client
	bucket string
}

// NewBlobs собирает склад и создаёт корзину, если её ещё нет: MinIO без корзины
// не принимает файлы.
func NewBlobs(endpoint, accessKey, secretKey, bucket string) (*Blobs, error) {
	cli, err := minio.New(endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(accessKey, secretKey, ""),
	})
	if err != nil {
		return nil, fmt.Errorf("не могу настроить клиент MinIO «%s»: %w", endpoint, err)
	}
	b := &Blobs{cli: cli, bucket: bucket}
	if err := b.ensureBucket(); err != nil {
		return nil, err
	}
	return b, nil
}

// ensureBucket создаёт корзину, если её нет.
func (b *Blobs) ensureBucket() error {
	ok, err := b.cli.BucketExists(context.Background(), b.bucket)
	if err != nil {
		return blobFail("проверить корзину "+b.bucket, err)
	}
	if ok {
		return nil
	}
	if err := b.cli.MakeBucket(context.Background(), b.bucket, minio.MakeBucketOptions{}); err != nil {
		return blobFail("создать корзину "+b.bucket, err)
	}
	return nil
}

// Put кладёт файл под ключом key.
func (b *Blobs) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if _, err := b.cli.PutObject(ctx, b.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return blobFail("положить файл "+key, err)
	}
	return nil
}

// Get читает файл по ключу; если нет — domain.ErrNotFound.
func (b *Blobs) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := b.cli.GetObject(ctx, b.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, blobFail("открыть файл "+key, err)
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(io.LimitReader(obj, maxBlob))
	if err != nil {
		if missingBlob(err) {
			return nil, fmt.Errorf("файл %s: %w", key, domain.ErrNotFound)
		}
		return nil, blobFail("прочитать файл "+key, err)
	}
	return data, nil
}

// Remove удаляет файл по ключу; отсутствие файла — не ошибка.
func (b *Blobs) Remove(ctx context.Context, key string) error {
	if err := b.cli.RemoveObject(ctx, b.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return blobFail("удалить файл "+key, err)
	}
	return nil
}

// missingBlob отвечает, говорит ли ошибка, что файла на складе нет.
func missingBlob(err error) bool {
	var resp minio.ErrorResponse
	return errors.As(err, &resp) && resp.Code == "NoSuchKey"
}

// blobFail заворачивает ошибку склада в UpstreamError: MinIO — внешний сервис,
// попытку можно повторить.
func blobFail(what string, err error) error {
	return domain.NewUpstream("minio", fmt.Errorf("не могу %s: %w", what, err))
}
