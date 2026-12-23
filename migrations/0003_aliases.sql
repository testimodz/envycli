-- 0003_aliases.sql
-- Tabel alias device agar bisa pakai nama pendek daripada ketik serial panjang.

CREATE TABLE IF NOT EXISTS aliases (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    description TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS alias_members (
    id         BIGSERIAL PRIMARY KEY,
    alias_id   BIGINT      NOT NULL REFERENCES aliases(id) ON DELETE CASCADE,
    serial     TEXT        NOT NULL,
    UNIQUE(alias_id, serial)
);

CREATE INDEX idx_alias_members_serial ON alias_members(serial);
