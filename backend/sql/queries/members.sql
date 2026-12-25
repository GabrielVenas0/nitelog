-- name: ListProjectMembers :many
-- A deactivated account has no access, so it is left out until it is reactivated.
SELECT pm.user_id, u.username, pm.role, pm.status
FROM projects_members pm
INNER JOIN users u ON u.id = pm.user_id
WHERE pm.project_id = $1
  AND pm.status IN ('ACTIVE', 'INVITED', 'PENDING')
  AND u.deactivated_at IS NULL
ORDER BY LOWER(u.username), u.username;
