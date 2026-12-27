package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 9 (feat/storage).
// ОТВЕТСТВЕННОСТЬ: ItemRepository — хранение карточек в таблице items.
// РЕАЛИЗУЕТ ПОРТ: ItemRepository (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: context, errors, fmt, pgx, pgxpool, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: отсутствующая карточка даёт domain.ErrNotFound; ошибки базы можно повторить (UpstreamError).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/microcontent-lab/bot/internal/domain"
)

// Items хранит карточки заданий в Postgres.
type Items struct {
	pool *pgxpool.Pool
}

// NewItems собирает хранилище карточек поверх пула соединений.
func NewItems(pool *pgxpool.Pool) *Items {
	return &Items{pool: pool}
}

// itemColumns — колонки карточки в одном порядке для записи и чтения.
const itemColumns = `question, source_url, status, script, created_at, updated_at`

// scriptJSON превращает сценарий карточки в байты для JSONB; без сценария — NULL.
func scriptJSON(item *domain.Item) ([]byte, error) {
	if item.Script == nil {
		return nil, nil
	}
	raw, err := json.Marshal(item.Script)
	if err != nil {
		return nil, fmt.Errorf("не могу закодировать сценарий карточки %d: %w", item.ID, err)
	}
	return raw, nil
}

// Save создаёт карточку и прописывает ей ID; карточку с ID обновляет.
// Обновление несуществующей карточки — domain.ErrNotFound.
func (r *Items) Save(ctx context.Context, item *domain.Item) error {
	script, err := scriptJSON(item)
	if err != nil {
		return err
	}
	if item.ID == 0 {
		return r.insert(ctx, item, script)
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE items SET question = $1, source_url = $2, status = $3, script = $4, updated_at = $5
		WHERE id = $6`,
		item.Question.Text, item.SourceURL, item.Status, script, item.UpdatedAt, item.ID)
	if err != nil {
		return fail("обновить карточку", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("карточка %d: %w", item.ID, domain.ErrNotFound)
	}
	return nil
}

// insert записывает новую карточку и заполняет item.ID.
func (r *Items) insert(ctx context.Context, item *domain.Item, script []byte) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO items (`+itemColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		item.Question.Text, item.SourceURL, item.Status, script, item.CreatedAt, item.UpdatedAt,
	).Scan(&item.ID)
	if err != nil {
		return fail("создать карточку", err)
	}
	return nil
}

// ByID возвращает карточку по ID; такой нет — domain.ErrNotFound.
func (r *Items) ByID(ctx context.Context, id int64) (*domain.Item, error) {
	return r.one(ctx, "FROM items WHERE id = $1", id, fmt.Sprintf("карточка %d", id))
}

// BySourceURL возвращает карточку по ссылке-источнику; такой нет — domain.ErrNotFound.
func (r *Items) BySourceURL(ctx context.Context, link string) (*domain.Item, error) {
	return r.one(ctx, "FROM items WHERE source_url = $1", link, "карточка со ссылкой "+link)
}

// one читает одну карточку: tail — хвост запроса с одним аргументом arg, what — имя карточки для ошибки.
func (r *Items) one(ctx context.Context, tail string, arg any, what string) (*domain.Item, error) {
	var (
		item   domain.Item
		script []byte // JSONB сценария: nil, пока сценарий не написан
	)
	err := r.pool.QueryRow(ctx, `
		SELECT id, `+itemColumns+`
		`+tail, arg,
	).Scan(&item.ID, &item.Question.Text, &item.SourceURL, &item.Status,
		&script, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%s: %w", what, domain.ErrNotFound)
	}
	if err != nil {
		return nil, fail("прочитать карточку", err)
	}
	if len(script) > 0 {
		var s domain.Script
		if err := json.Unmarshal(script, &s); err != nil {
			return nil, fail("разобрать сценарий карточки "+what, err)
		}
		item.Script = &s
	}
	return &item, nil
}

// fail заворачивает ошибку базы в UpstreamError: база — внешний сервис, попытку можно повторить.
func fail(what string, err error) error {
	return domain.NewUpstream("postgres", fmt.Errorf("не могу %s: %w", what, err))
}
