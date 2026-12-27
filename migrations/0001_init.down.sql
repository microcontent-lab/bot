-- Откат миграции 0001: сносит четыре таблицы. Порядок важен — сначала зависимые.
-- Таблица применённых миграций schema_migrations остаётся.
DROP TABLE IF EXISTS publications;
DROP TABLE IF EXISTS moderations;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS items;
