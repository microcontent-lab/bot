package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 14 (feat/voice).
// ОТВЕТСТВЕННОСТЬ: AssetRepository — файлы-детали карточки в таблице assets.
// РЕАЛИЗУЕТ ПОРТ: AssetRepository (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: context, pgxpool, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: повторная запись той же сцены обновляет строку, а не плодит дубликат;
// ByItem отдаёт все файлы карточки; ошибка базы — UpstreamError (попытку можно повторить).

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/microcontent-lab/bot/internal/domain"
)

// Assets хранит файлы-детали карточек в Postgres.
type Assets struct {
	pool *pgxpool.Pool
}

// NewAssets собирает хранилище файлов поверх пула соединений.
func NewAssets(pool *pgxpool.Pool) *Assets {
	return &Assets{pool: pool}
}

// Save создаёт запись файла или обновляет её: уникальность держит индекс
// (карточка, вид, номер) — повтор задачи не плодит дубликаты.
func (r *Assets) Save(ctx context.Context, asset *domain.Asset) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO assets (item_id, kind, no, blob_key, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (item_id, kind, no) DO UPDATE SET blob_key = EXCLUDED.blob_key
		RETURNING id, created_at`,
		asset.ItemID, asset.Kind, asset.No, asset.BlobKey, asset.CreatedAt,
	).Scan(&asset.ID, &asset.CreatedAt)
	if err != nil {
		return fail("сохранить файл карточки", err)
	}
	return nil
}

// ByItem возвращает все файлы карточки по возрастанию номера сцены.
func (r *Assets) ByItem(ctx context.Context, itemID int64) ([]domain.Asset, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, item_id, kind, no, blob_key, created_at
		FROM assets WHERE item_id = $1
		ORDER BY no, id`, itemID)
	if err != nil {
		return nil, fail("прочитать файлы карточки", err)
	}
	defer rows.Close()

	var out []domain.Asset
	for rows.Next() {
		var a domain.Asset
		if err := rows.Scan(&a.ID, &a.ItemID, &a.Kind, &a.No, &a.BlobKey, &a.CreatedAt); err != nil {
			return nil, fail("прочитать файл карточки", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fail("дочитать файлы карточки", err)
	}
	return out, nil
}
