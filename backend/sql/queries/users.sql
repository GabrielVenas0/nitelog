-- name: CreateUser :one
INSERT INTO users (username, email, password_hash, global_role, approved_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserByID :one
SELECT id, username, email, global_role
FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT id, username, email, password_hash, global_role, deactivated_at, approved_at
FROM users
WHERE username = $1;

-- name: UpdateUserPasswordHash :exec
UPDATE users
SET password_hash = $2, updated_at = NOW()
WHERE id = $1;

-- name: SeedUser :execrows
INSERT INTO users (username, email, password_hash, global_role, approved_at)
VALUES($1, $2, $3, $4, NOW())
ON CONFLICT DO NOTHING;

-- name: UserEmailExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE LOWER(email) = LOWER(sqlc.arg(email)));

-- name: ListPendingUsers :many
SELECT id, username, email, created_at
FROM users
WHERE approved_at IS NULL AND deactivated_at IS NULL
ORDER BY created_at ASC;

-- name: ApproveUser :execrows
UPDATE users
SET approved_at = NOW(), updated_at = NOW()
WHERE id = $1 AND approved_at IS NULL AND deactivated_at IS NULL;

-- name: DeletePendingUser :execrows
-- Only an account that was never approved can be deleted.
DELETE FROM users
WHERE id = $1 AND approved_at IS NULL;

-- name: ListAccounts :many
SELECT id, username, email, global_role, deactivated_at
FROM users
WHERE approved_at IS NOT NULL
ORDER BY LOWER(username), username;

-- name: LockActiveAdmins :many
-- Changes to who is an active admin take this lock, so they happen one at a time.
SELECT id
FROM users
WHERE global_role = 'NITE_ADMIN' AND deactivated_at IS NULL AND approved_at IS NOT NULL
ORDER BY id
FOR UPDATE;

-- name: SetGlobalRole :execrows
UPDATE users
SET global_role = $2, updated_at = NOW()
WHERE id = $1 AND approved_at IS NOT NULL AND deactivated_at IS NULL;

-- name: DeactivateUser :execrows
UPDATE users
SET deactivated_at = NOW(), updated_at = NOW()
WHERE id = $1 AND approved_at IS NOT NULL AND deactivated_at IS NULL;

-- name: ReactivateUser :execrows
UPDATE users
SET deactivated_at = NULL, updated_at = NOW()
WHERE id = $1 AND deactivated_at IS NOT NULL;
