-- name: CreateMachine :one
INSERT INTO machines (name, host, port)
VALUES ($1, $2, $3)
RETURNING id, name, host, port, enabled;

-- name: GetMachineByID :one
SELECT id, name, host, port, enabled
FROM machines
WHERE id = $1;

-- name: ListMachines :many
SELECT id, name, host, port, enabled
FROM machines
ORDER BY id;

-- name: ListEnabledMachines :many
SELECT id, name, host, port, enabled
FROM machines
WHERE enabled = TRUE
ORDER BY id;

-- name: UpdateMachine :one
UPDATE machines
SET name = $2,
    host = $3,
    port = $4
WHERE id = $1
RETURNING id, name, host, port, enabled;

-- name: DeleteMachine :one
DELETE FROM machines
WHERE id = $1
RETURNING id;