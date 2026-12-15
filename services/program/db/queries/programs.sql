-- name: CreateProgram :one
INSERT INTO programs (name, custom_code)
VALUES ($1, $2)
RETURNING id, name, code;

-- name: GetProgramByID :one
SELECT id, name, code
FROM programs
WHERE id = $1;

-- name: UpdateProgram :one
UPDATE programs
SET name = $2
WHERE id = $1
RETURNING id, name, code;

-- name: DeleteProgram :one
DELETE FROM programs AS p
WHERE p.id = $1
  AND NOT EXISTS (
    SELECT 1
    FROM program_versions AS v
    WHERE v.program_id = p.id
  )
RETURNING p.id;

-- name: ListPrograms :many
SELECT id, name, code
FROM programs
ORDER BY id;
