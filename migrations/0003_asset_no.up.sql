-- Миграция 0003: номер сцены у файлов-деталей (озвучка и карточки по сценам).
-- Применяется командой «bot migrate up»; файлы вшиты в программу (migrations/embed.go).

ALTER TABLE assets ADD COLUMN no INT NOT NULL DEFAULT 0;

-- Одна строка на (карточка, вид, номер): повтор задачи не плодит дубликаты,
-- а запись озвучки сцены обновляется на месте.
CREATE UNIQUE INDEX assets_item_kind_no ON assets (item_id, kind, no);
