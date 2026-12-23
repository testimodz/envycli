-- 0001_init.sql
-- Skema awal Envy CLI Tool: device inventory, riwayat run paralel, dan sesi logcat.

CREATE TABLE IF NOT EXISTS devices (
    id              BIGSERIAL PRIMARY KEY,
    serial          TEXT        NOT NULL UNIQUE,
    model           TEXT        NOT NULL DEFAULT '',
    product         TEXT        NOT NULL DEFAULT '',
    device          TEXT        NOT NULL DEFAULT '',
    android_version TEXT        NOT NULL DEFAULT '',
    sdk             TEXT        NOT NULL DEFAULT '',
    connection      TEXT        NOT NULL DEFAULT 'usb',
    state           TEXT        NOT NULL DEFAULT 'device',
    online          BOOLEAN     NOT NULL DEFAULT TRUE,
    first_seen_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS runs (
    id          BIGSERIAL PRIMARY KEY,
    kind        TEXT        NOT NULL, -- install | shell | pull | push
    target      TEXT        NOT NULL,
    args        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    status      TEXT        NOT NULL DEFAULT 'running', -- running | ok | failed | partial
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS run_results (
    id          BIGSERIAL PRIMARY KEY,
    run_id      BIGINT      NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    serial      TEXT        NOT NULL,
    status      TEXT        NOT NULL, -- ok | failed
    exit_code   INT         NOT NULL DEFAULT 0,
    duration_ms BIGINT      NOT NULL DEFAULT 0,
    output      TEXT        NOT NULL DEFAULT '',
    error       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_run_results_run_id ON run_results (run_id);
CREATE INDEX IF NOT EXISTS idx_run_results_serial ON run_results (serial);

CREATE TABLE IF NOT EXISTS command_history (
    id          BIGSERIAL PRIMARY KEY,
    command     TEXT        NOT NULL,
    serial      TEXT        NOT NULL DEFAULT '',
    exit_code   INT         NOT NULL DEFAULT 0,
    duration_ms BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_command_history_created_at ON command_history (created_at DESC);

CREATE TABLE IF NOT EXISTS logcat_sessions (
    id            BIGSERIAL PRIMARY KEY,
    serial        TEXT        NOT NULL,
    package       TEXT        NOT NULL DEFAULT '',
    pids          INT[]       NOT NULL DEFAULT '{}',
    lines         BIGINT      NOT NULL DEFAULT 0,
    filtered      BIGINT      NOT NULL DEFAULT 0,
    started_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_logcat_sessions_serial ON logcat_sessions (serial);
