-- name: UpsertDeployment :one
INSERT INTO deployments (
    machine_id,
    program_id,
    version_no,
    remote_path,
    checksum
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (machine_id, program_id)
DO UPDATE SET
    version_no = EXCLUDED.version_no,
    remote_path = EXCLUDED.remote_path,
    checksum = EXCLUDED.checksum,
    status = 'deployed',
    updated_at = NOW()
RETURNING *;

-- name: GetDeployment :one
SELECT *
FROM deployments
WHERE machine_id = $1 AND program_id = $2;

-- name: GetDeploymentByPath :one
SELECT d.* FROM deployments d
JOIN machines m ON m.id = d.machine_id
WHERE d.machine_id = $1 AND d.remote_path = $2
  AND m.enabled AND m.host = $3 AND m.port = $4;

-- name: UpdateDeploymentStatus :one
UPDATE deployments
SET status = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: ListMachinePaths :many
SELECT remote_path FROM deployments WHERE machine_id = $1;

-- name: ListDeployments :many
SELECT *
FROM deployments
ORDER BY program_id, machine_id;
