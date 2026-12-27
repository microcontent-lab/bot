// Package migrations хранит SQL-файлы миграций базы, вшитые в программу при сборке.
package migrations

import "embed"

// FS — все SQL-файлы миграций: NNNN_имя.up.sql (вперёд) и NNNN_имя.down.sql (назад).
// Применяет их postgres.MigrateUp и postgres.MigrateDown.
//
//go:embed *.sql
var FS embed.FS
