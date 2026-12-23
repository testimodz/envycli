-- 0002_scenario.sql
-- Detail langkah untuk run berjenis scenario.

CREATE TABLE IF NOT EXISTS scenario_steps (
    id          BIGSERIAL PRIMARY KEY,
    run_id      BIGINT      NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    step_index  INT         NOT NULL,
    action      TEXT        NOT NULL,
    target      TEXT        NOT NULL DEFAULT '',
    serial      TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'ok',
    duration_ms BIGINT      NOT NULL DEFAULT 0,
    output      TEXT        NOT NULL DEFAULT '',
    error       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_scenario_steps_run_id ON scenario_steps (run_id);
