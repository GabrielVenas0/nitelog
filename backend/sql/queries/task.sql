-- name: CreateTask :one
INSERT INTO tasks (name, description, project_id, creator_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetProjectTask :one
SELECT *
FROM tasks
WHERE id = $1 AND project_id = $2;

-- name: UpdateProjectTask :one
UPDATE tasks
SET name = $3, description = $4, updated_at = NOW()
WHERE id = $1 AND project_id = $2
RETURNING *;

-- name: UpdateProjectTaskStatus :one
UPDATE tasks
SET status = $3, updated_at = NOW()
WHERE id = $1 AND project_id = $2
RETURNING *;

-- name: SetTaskIssueURL :exec
UPDATE tasks
SET issue_url = $2
WHERE id = $1;

-- name: DeleteProjectTask :exec
DELETE FROM tasks
WHERE id = $1 AND project_id = $2;

-- name: ListProjectTasks :many
SELECT *
FROM tasks
WHERE project_id = $1
ORDER BY created_at, id;
