-- name: LockProgram :one
SELECT id FROM programs WHERE id = $1 FOR UPDATE;

-- name: FindMachineImport :one
SELECT v.* FROM program_versions v
JOIN machine_imports m ON m.version_id = v.id
WHERE m.program_id = $1 AND m.base_version_no = $2
  AND m.machine_id = $3 AND m.checksum = $4;

-- name: SaveMachineImport :exec
INSERT INTO machine_imports (program_id, base_version_no, machine_id, checksum, version_id)
VALUES ($1, $2, $3, $4, $5);

-- name: CreateVersion :one
INSERT INTO program_versions (program_id, version_no, storage_key)
VALUES ($1, $2, $3)
RETURNING id, program_id, version_no, storage_key, status;

-- name: ListProgramVersions :many
SELECT version_no, status, storage_key
FROM program_versions
WHERE program_id = $1
ORDER BY version_no;

-- name: GetProgramVersion :one
SELECT id, program_id, version_no, status, storage_key
FROM program_versions
WHERE program_id = $1 AND version_no = $2;

-- name: CheckProgramVersion :one
UPDATE program_versions
SET status = 'checked'
WHERE program_id = $1 AND version_no = $2 AND status = 'draft'
RETURNING program_id, version_no, status;

-- name: ApproveProgramVersion :one
UPDATE program_versions
SET status = 'approved'
WHERE program_id = $1 AND version_no = $2 AND status = 'checked'
RETURNING program_id, version_no, status;

-- name: GetNextVersionNo :one
SELECT (COALESCE(MAX(version_no), 0) + 1)::integer AS next_version_no
FROM program_versions
WHERE program_id = $1;
