-- name: CreateProject :one
INSERT INTO projects (name, github_repo)
VALUES ($1, $2)
RETURNING *;

-- name: AddProjectMember :exec
INSERT INTO projects_members (project_id, user_id, role)
VALUES ($1, $2, $3);

-- name: GetProjectById :one
SELECT id, name, created_at, updated_at, github_repo
FROM projects
WHERE id = $1 LIMIT 1;

-- name: UpdateProjectGithubRepo :one
-- Só altera se o usuário for admin do projeto.
UPDATE projects
SET github_repo = sqlc.narg('github_repo'), updated_at = NOW()
WHERE id = sqlc.arg('project_id')
  AND EXISTS (
    SELECT 1
    FROM projects_members pm
    WHERE pm.project_id = projects.id
      AND pm.user_id = sqlc.arg('user_id')
      AND pm.role = 'admin'
  )
RETURNING *;

-- name: GetMyProjects :many
SELECT p.id, p.name, p.created_at, p.updated_at, p.github_repo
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