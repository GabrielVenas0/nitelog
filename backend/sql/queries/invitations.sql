-- name: SaveInvitation :one
-- Inviting the same email again replaces the open invitation, so the old link stops working.
INSERT INTO invitations (token_hash, email, created_by, expires_at)
VALUES ($1, $2, $3, NOW() + INTERVAL '7 days')
ON CONFLICT (LOWER(email)) WHERE used_at IS NULL
DO UPDATE SET token_hash = EXCLUDED.token_hash,
              email = EXCLUDED.email,
              created_by = EXCLUDED.created_by,
              created_at = NOW(),
              expires_at = EXCLUDED.expires_at
RETURNING id, email, expires_at;

-- name: ListOpenInvitations :many
SELECT id, email, expires_at
FROM invitations
WHERE used_at IS NULL AND expires_at > NOW()
ORDER BY created_at DESC;

-- name: GetOpenInvitationEmail :one
SELECT email
FROM invitations
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW();

-- name: UseInvitation :one
-- Marks the invitation as used in one step, so it cannot create two accounts.
UPDATE invitations
SET used_at = NOW()
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()
RETURNING email;

-- name: DeleteOpenInvitation :execrows
DELETE FROM invitations
WHERE id = $1 AND used_at IS NULL;
