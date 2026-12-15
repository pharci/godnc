CREATE TABLE IF NOT EXISTS programs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL
);

ALTER TABLE programs ADD COLUMN IF NOT EXISTS custom_code TEXT NOT NULL DEFAULT '';
ALTER TABLE programs ADD COLUMN IF NOT EXISTS code TEXT GENERATED ALWAYS AS (
    COALESCE(NULLIF(custom_code, ''), 'P' || lpad(id::text, GREATEST(4, length(id::text)), '0'))
) STORED NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS programs_code_unique ON programs (code);

CREATE TABLE IF NOT EXISTS program_versions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    program_id bigint NOT NULL REFERENCES programs(id),
    version_no integer NOT NULL,
    storage_key text NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    UNIQUE (program_id, version_no)
);

CREATE TABLE IF NOT EXISTS machine_imports (
    program_id bigint NOT NULL,
    base_version_no integer NOT NULL,
    machine_id bigint NOT NULL,
    checksum text NOT NULL,
    version_id bigint NOT NULL UNIQUE REFERENCES program_versions(id),
    PRIMARY KEY (program_id, base_version_no, machine_id, checksum),
    FOREIGN KEY (program_id, base_version_no)
        REFERENCES program_versions(program_id, version_no)
);
