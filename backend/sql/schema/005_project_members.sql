-- +goose Up
-- Guest is a visitor without an account, not a role inside a project. An ACTIVE
-- project guest could only read, so it becomes a request that a manager reviews
-- instead of getting write access by itself.
UPDATE projects_members SET status = 'PENDING' WHERE role = 'GUEST' AND status = 'ACTIVE';
UPDATE projects_members SET role = 'MEMBER' WHERE role = 'GUEST';
ALTER TABLE projects_members DROP CONSTRAINT projects_members_role_check;
ALTER TABLE projects_members ADD CONSTRAINT projects_members_role_check
    CHECK (role IN ('PROJECT_MANAGER', 'MEMBER'));

-- Set while a removed person has not come back. An invitation that is declined or
-- cancelled returns to REMOVED when this is set, so it cannot erase the removal.
ALTER TABLE projects_members ADD COLUMN removed_at TIMESTAMPTZ;
UPDATE projects_members SET removed_at = NOW() WHERE status = 'REMOVED';

CREATE INDEX projects_members_user_id_idx ON projects_members (user_id);

-- +goose Down
DROP INDEX projects_members_user_id_idx;
ALTER TABLE projects_members DROP COLUMN removed_at;
ALTER TABLE projects_members DROP CONSTRAINT projects_members_role_check;
ALTER TABLE projects_members ADD CONSTRAINT projects_members_role_check
    CHECK (role IN ('PROJECT_MANAGER', 'MEMBER', 'GUEST'));
