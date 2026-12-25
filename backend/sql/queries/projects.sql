-- name: CreateProject :one
INSERT INTO projects (name, github_repo)
VALUES ($1, $2)
RETURNING *;

-- name: AddProjectMember :exec
INSERT INTO projects_members (project_id, user_id, role, status)
VALUES ($1, $2, $3, $4);

-- name: GetProjectById :one
SELECT id, name, visibility, github_repo, created_at, updated_at
FROM projects
WHERE id = $1 LIMIT 1;

-- name: UpdateProjectGithubRepo :one
-- NITE_ADMIN ou PROJECT_MANAGER ativo; um GUEST global nunca altera nada.
UPDATE projects
SET github_repo = sqlc.narg('github_repo'), updated_at = NOW()
WHERE projects.id = sqlc.arg('project_id')
  AND EXISTS (
    SELECT 1
    FROM users u
    LEFT JOIN projects_members pm ON pm.user_id = u.id AND pm.project_id = projects.id
    WHERE u.id = sqlc.arg('user_id')
      AND (
        u.global_role = 'NITE_ADMIN'
        OR (u.global_role = 'MEMBER' AND pm.role = 'PROJECT_MANAGER' AND pm.status = 'ACTIVE')
      )
  )
RETURNING *;

-- name: GetMyProjects :many
SELECT p.id, p.name, p.visibility, p.github_repo, p.created_at, p.updated_at
FROM projects p
INNER JOIN projects_members pm ON p.id = pm.project_id
WHERE pm.user_id = $1
ORDER BY p.name ASC;

-- name: GetExploreProjects :many
SELECT id, name, created_at
FROM projects
WHERE id NOT IN (
  SELECT project_id
  FROM projects_members
  WHERE user_id = $1
)
ORDER BY created_at DESC;