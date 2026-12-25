-- name: CreateUser :one
INSERT INTO users (username, email, password_hash, global_role)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByID :one
SELECT id, username, email, global_role
FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT id, username, email, password_hash, global_role, deactivated_at
FROM users
WHERE username = $1;

-- name: UpdateUserPasswordHash :exec
UPDATE users
SET password_hash = $2, updated_at = NOW()
WHERE id = $1;

-- name: SeedUser :execrows
INSERT INTO users (username, email, password_hash, global_role)
VALUES($1, $2, $3, $4)
ON CONFLICT DO NOTHING;
