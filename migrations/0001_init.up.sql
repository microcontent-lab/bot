-- Миграция 0001: четыре таблицы — карточки, файлы, премодерация, публикации.
-- Применяется командой «bot migrate up»; файлы вшиты в программу (migrations/embed.go).

-- Карточка задания: статья на входе, история и ролик на выходе.
CREATE TABLE items (
    id         BIGSERIAL   PRIMARY KEY,
    question   TEXT        NOT NULL,
    source_url TEXT        NOT NULL DEFAULT '',
    status     TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- Файлы карточки (обложка, кадр, озвучка, ролик) лежат в хранилище; здесь только адреса.
CREATE TABLE assets (
    id         BIGSERIAL   PRIMARY KEY,
    item_id    BIGINT      NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL,
    blob_key   TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX assets_item_idx ON assets (item_id);

-- Премодерация: взрослый смотрит карточку до публикации.
CREATE TABLE moderations (
    id         BIGSERIAL   PRIMARY KEY,
    item_id    BIGINT      NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    status     TEXT        NOT NULL,
    comment    TEXT        NOT NULL DEFAULT '',
    decided_by TEXT        NOT NULL DEFAULT '',
    decided_at TIMESTAMPTZ -- пусто, пока вердикт не вынесен
);

CREATE INDEX moderations_item_idx ON moderations (item_id);

-- Посты карточки на площадках: Telegram, VK, Max.
CREATE TABLE publications (
    id           BIGSERIAL   PRIMARY KEY,
    item_id      BIGINT      NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    platform     TEXT        NOT NULL,
    status       TEXT        NOT NULL,
    url          TEXT        NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ -- пусто, пока пост не опубликован
);

CREATE INDEX publications_item_idx ON publications (item_id);
