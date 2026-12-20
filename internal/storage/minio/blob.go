package minio

// СЛОЙ: storage. ЗАДАЧА: шаг 11.
// ОТВЕТСТВЕННОСТЬ: BlobStorage — Put/Get/Delete в MinIO.
// РЕАЛИЗУЕТ ПОРТ: BlobStorage.
// МОЖНО ИМПОРТИРОВАТЬ: minio-go, internal/config, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: отсутствие объекта -> domain.ErrNotFound.
