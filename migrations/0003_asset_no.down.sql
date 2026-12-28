-- Откат миграции 0003: убираем номер сцены у файлов-деталей.

DROP INDEX IF EXISTS assets_item_kind_no;
ALTER TABLE assets DROP COLUMN IF EXISTS no;
