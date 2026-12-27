package postgres

// СЛОЙ: storage. ЗАДАЧА: шаг 9 (feat/storage).
// ОТВЕТСТВЕННОСТЬ: применить и откатить миграции — SQL-файлы из папки migrations, вшитые в программу.
// МОЖНО ИМПОРТИРОВАТЬ: context, errors, fmt, io/fs, sort, strings, pgx, pgxpool, пакет migrations.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: up применяет только неприменённое, down откатывает с конца; два процесса не мешают друг другу.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/microcontent-lab/bot/migrations"
)

const (
	// lockKey — номер замка в Postgres: пока один процесс мигрирует базу, второй ждёт.
	lockKey int64 = 4217_0001
	// migrationsTable — таблица «что применено»: по одной строке на версию.
	migrationsTable = "schema_migrations"
	// суффиксы имён файлов: вперёд и назад.
	upSuffix   = ".up.sql"
	downSuffix = ".down.sql"
)

// migration — одна версия схемы: SQL «вперёд» и «назад».
type migration struct {
	version string
	up      string
	down    string
}

// MigrateUp применяет все миграции, которых ещё нет в таблице применённых; возвращает их версии.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	all, err := load()
	if err != nil {
		return nil, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("нет соединения с базой: %w", err)
	}
	defer conn.Release()

	// Всё в одной транзакции: либо применяются все новые миграции, либо ни одна.
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("не могу начать транзакцию миграций: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // после Commit откат ничего не делает

	// Замок живёт до конца транзакции: второй процесс ждёт здесь и видит уже применённое.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return nil, fmt.Errorf("не могу занять замок миграций: %w", err)
	}
	applied, err := appliedList(ctx, tx)
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	for _, v := range applied {
		done[v] = true
	}

	var versions []string
	for _, m := range all {
		if done[m.version] {
			continue // уже применена ранним запуском
		}
		if _, err := tx.Exec(ctx, m.up); err != nil {
			return nil, fmt.Errorf("миграция %s не применилась: %w", m.version, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+migrationsTable+" (version) VALUES ($1)", m.version); err != nil {
			return nil, fmt.Errorf("не могу записать миграцию %s: %w", m.version, err)
		}
		versions = append(versions, m.version)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("не могу закрепить миграции: %w", err)
	}
	return versions, nil
}

// MigrateDown откатывает последние n применённых миграций (n = 0 — одну); возвращает их версии.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool, n int) ([]string, error) {
	if n <= 0 {
		n = 1
	}
	all, err := load()
	if err != nil {
		return nil, err
	}
	byVersion := map[string]migration{}
	for _, m := range all {
		byVersion[m.version] = m
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("нет соединения с базой: %w", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("не могу начать транзакцию миграций: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return nil, fmt.Errorf("не могу занять замок миграций: %w", err)
	}
	applied, err := appliedList(ctx, tx)
	if err != nil {
		return nil, err
	}

	// Идём с конца: последние применённые — первые на откат.
	var versions []string
	for i := len(applied) - 1; i >= 0 && len(versions) < n; i-- {
		v := applied[i]
		m, ok := byVersion[v]
		if !ok || m.down == "" {
			return nil, fmt.Errorf("для миграции %s нет SQL отката", v)
		}
		if _, err := tx.Exec(ctx, m.down); err != nil {
			return nil, fmt.Errorf("откат миграции %s не удался: %w", v, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM "+migrationsTable+" WHERE version = $1", v); err != nil {
			return nil, fmt.Errorf("не могу убрать миграцию %s из применённых: %w", v, err)
		}
		versions = append(versions, v)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("не могу закрепить откат миграций: %w", err)
	}
	return versions, nil
}

// appliedList создаёт таблицу миграций, если её нет, и возвращает применённые версии по порядку.
func appliedList(ctx context.Context, tx pgx.Tx) ([]string, error) {
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+migrationsTable+` (
		version    TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return nil, fmt.Errorf("не могу создать таблицу миграций: %w", err)
	}
	rows, err := tx.Query(ctx, "SELECT version FROM "+migrationsTable+" ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("не могу прочитать применённые миграции: %w", err)
	}
	defer rows.Close()
	var versions []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("не могу прочитать версию миграции: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("не могу прочитать применённые миграции: %w", err)
	}
	// Закрываем строки до следующих запросов: соединение у транзакции одно.
	rows.Close()
	return versions, nil
}

// load читает вшитые файлы миграций и возвращает их по порядку версий.
func load() ([]migration, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("не могу прочитать файлы миграций: %w", err)
	}
	up, down := map[string]string{}, map[string]string{}
	for _, e := range entries {
		name := e.Name()
		body, err := migrations.FS.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("не могу прочитать файл %s: %w", name, err)
		}
		switch {
		case strings.HasSuffix(name, upSuffix):
			up[strings.TrimSuffix(name, upSuffix)] = string(body)
		case strings.HasSuffix(name, downSuffix):
			down[strings.TrimSuffix(name, downSuffix)] = string(body)
		}
	}
	if len(up) == 0 {
		return nil, errors.New("вшитых файлов миграций не найдено")
	}
	list := make([]migration, 0, len(up))
	for v, sql := range up {
		list = append(list, migration{version: v, up: sql, down: down[v]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })
	return list, nil
}
