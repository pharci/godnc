CREATE TABLE IF NOT EXISTS machines (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    host TEXT NOT NULL,
    port INTEGER NOT NULL DEFAULT 55555,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,

    UNIQUE (host, port)
);

CREATE TABLE IF NOT EXISTS transfers (
    id BIGSERIAL PRIMARY KEY,
    machine_id BIGINT NOT NULL REFERENCES machines(id),
    program_id BIGINT NOT NULL,
    version_no INTEGER NOT NULL,
    remote_path TEXT,
    checksum TEXT,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'success', 'failed')),
    error_message TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ
);

-- Для прежних передач факт записи неизвестен.
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS unchanged BOOLEAN;

CREATE TABLE IF NOT EXISTS deployments (
    id BIGSERIAL PRIMARY KEY,
    machine_id BIGINT NOT NULL REFERENCES machines(id),
    program_id BIGINT NOT NULL,
    version_no INTEGER NOT NULL,
    remote_path TEXT NOT NULL,
    checksum TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'deployed'
        CHECK (status IN ('deployed', 'modified', 'missing', 'unknown')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (machine_id, program_id),
    UNIQUE (machine_id, remote_path)
);
