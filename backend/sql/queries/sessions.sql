-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at)
VALUES ($1, $2, NOW() + INTERVAL '7 days');

-- name: UseSession :one
-- Validates the session and the account and renews the idle window in one step.
UPDATE sessions s
SET last_used_at = NOW()
FROM users u
WHERE s.token_hash = $1
  AND s.expires_at > NOW()
  AND s.last_used_at > NOW() - INTERVAL '24 hours'
  AND u.id = s.user_id
  AND u.deactivated_at IS NULL
  AND u.approved_at IS NOT NULL
RETURNING s.user_id;

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE token_hash = $1;

-- name: DeleteUserSessions :exec
DELETE FROM sessions
WHERE user_id = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= NOW()
   OR last_used_at <= NOW() - INTERVAL '24 hours';
