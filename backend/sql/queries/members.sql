-- name: ListProjectMembers :many
-- A deactivated account has no access, so it is left out until it is reactivated.
SELECT pm.user_id, u.username, pm.role, pm.status
FROM projects_members pm
INNER JOIN users u ON u.id = pm.user_id
WHERE pm.project_id = $1
  AND pm.status IN ('ACTIVE', 'INVITED', 'PENDING')
  AND u.deactivated_at IS NULL
ORDER BY LOWER(u.username), u.username;

-- name: LockProject :one
-- Membership changes of a project take this lock, so they happen one at a time.
SELECT id
FROM projects
WHERE id = $1
FOR NO KEY UPDATE;

-- name: GetProjectMember :one
SELECT role, status, removed_at
FROM projects_members
WHERE project_id = $1 AND user_id = $2;

-- name: SetProjectMember :exec
INSERT INTO projects_members (project_id, user_id, role, status)
VALUES ($1, $2, $3, $4)
ON CONFLICT (project_id, user_id)
DO UPDATE SET role = EXCLUDED.role,
              status = EXCLUDED.status,
              removed_at = CASE EXCLUDED.status
                  WHEN 'ACTIVE' THEN NULL
                  WHEN 'REMOVED' THEN COALESCE(projects_members.removed_at, NOW())
                  ELSE projects_members.removed_at
              END;

-- name: DeleteProjectMember :exec
DELETE FROM projects_members
WHERE project_id = $1 AND user_id = $2;

-- name: HasOtherManager :one
SELECT EXISTS (
    SELECT 1
    FROM projects_members pm
    INNER JOIN users u ON u.id = pm.user_id
    WHERE pm.project_id = $1
      AND pm.user_id <> $2
      AND pm.role = 'PROJECT_MANAGER'
      AND pm.status = 'ACTIVE'
      AND u.deactivated_at IS NULL
);

-- name: ListMyProjectInvitations :many
SELECT p.id, p.name, p.visibility
FROM projects p
INNER JOIN projects_members pm ON pm.project_id = p.id
WHERE pm.user_id = $1 AND pm.status = 'INVITED'
ORDER BY p.name ASC;
