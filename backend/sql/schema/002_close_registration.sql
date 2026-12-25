-- +goose Up
-- An account can be used only after a NITE_ADMIN approves or invites it.
-- approved_at is NULL while the account waits.
ALTER TABLE users ADD COLUMN approved_at TIMESTAMPTZ;
UPDATE users SET approved_at = NOW() WHERE global_role <> 'GUEST';

-- Guest is a visitor without an account. Accounts that registered as GUEST were
-- never approved, so they lose their sessions and wait like new ones.
DELETE FROM sessions
WHERE user_id IN (SELECT id FROM users WHERE global_role = 'GUEST');

ALTER TABLE users DROP CONSTRAINT users_global_role_check;
UPDATE users SET global_role = 'MEMBER' WHERE global_role = 'GUEST';
ALTER TABLE users ALTER COLUMN global_role SET DEFAULT 'MEMBER';
ALTER TABLE users ADD CONSTRAINT users_global_role_check
    CHECK (global_role IN ('MEMBER', 'NITE_ADMIN'));

-- Only the SHA-256 hash of the invitation token is stored, never the token itself.
CREATE TABLE invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    email VARCHAR(255) NOT NULL,
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ
);

-- One open invitation per email: inviting again replaces the previous link.
CREATE UNIQUE INDEX invitations_open_email_idx ON invitations (LOWER(email))
    WHERE used_at IS NULL;

-- +goose Down
DROP TABLE invitations;

ALTER TABLE users DROP CONSTRAINT users_global_role_check;
ALTER TABLE users ALTER COLUMN global_role SET DEFAULT 'GUEST';
UPDATE users SET global_role = 'GUEST' WHERE approved_at IS NULL;
ALTER TABLE users ADD CONSTRAINT users_global_role_check
    CHECK (global_role IN ('GUEST', 'MEMBER', 'NITE_ADMIN'));
ALTER TABLE users DROP COLUMN approved_at;
