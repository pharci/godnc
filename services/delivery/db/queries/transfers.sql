-- name: CreateTransfer :one
INSERT INTO transfers (machine_id, program_id, version_no)
VALUES ($1, $2, $3)
RETURNING *;

-- name: CompleteTransfer :one
UPDATE transfers
SET status = 'success',
    remote_path = sqlc.arg(remote_path)::text,
    checksum = sqlc.arg(checksum)::text,
    unchanged = sqlc.arg(unchanged)::boolean,
    finished_at = NOW()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: FailTransfer :one
UPDATE transfers
SET status = 'failed',
    error_message = sqlc.arg(error_message)::text,
    finished_at = NOW()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: ListTransfers :many
SELECT *
FROM transfers
ORDER BY started_at DESC, id DESC;
