-- Миграция 0002: сценарий истории у карточки — сцены с текстом и ключевым словом (JSONB).
-- nil — сценарий ещё не написан.
ALTER TABLE items ADD COLUMN script JSONB;
