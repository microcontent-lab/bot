-- Откат миграции 0002.
ALTER TABLE items DROP COLUMN IF EXISTS script;
