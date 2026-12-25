-- name: CreateProject :one
INSERT INTO projects (name, github_repo, visibility)
VALUES ($1, $2, $3)
RETURNING *;

-- name: AddProjectMember :exec
INSERT INTO projects_members (project_id, user_id, role, status)
VALUES ($1, $2, $3, $4);

-- name: GetProjectById :one
SELECT id, name, visibility, github_repo, created_at, updated_at
FROM projects
WHERE id = $1 LIMIT 1;

-- name: GetProjectAccess :one
SELECT u.global_role, p.visibility, pm.role AS project_role
FROM users u
INNER JOIN projects p ON p.id = sqlc.arg(project_id)
LEFT JOIN projects_members pm ON pm.project_id = p.id AND pm.user_id = u.id AND pm.status = 'ACTIVE'
WHERE u.id = sqlc.arg(user_id);

-- name: UpdateProjectGithubRepo :one
UPDATE projects
SET github_repo = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateProjectVisibility :one
UPDATE projects
SET visibility = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: GetMyProjects :many
SELECT p.id, p.name, p.visibility, p.github_repo, p.created_at, p.updated_at
FROM projects p
INNER JOIN projects_members pm ON p.id = pm.project_id
WHERE pm.user_id = $1
  AND pm.status = 'ACTIVE'
ORDER BY p.name ASC;

-- name: GetExploreProjects :many
SELECT p.id, p.name, p.created_at
FROM projects p
INNER JOIN users u ON u.id = sqlc.arg(user_id)
WHERE (p.visibility = 'PUBLIC' OR u.global_role = 'NITE_ADMIN')
  AND NOT EXISTS (
    SELECT 1
    FROM projects_members pm
    WHERE pm.project_id = p.id AND pm.user_id = u.id AND pm.status = 'ACTIVE'
  )
ORDER BY p.created_at DESC;
