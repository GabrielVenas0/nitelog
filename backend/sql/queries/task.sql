-- name: CreateTask :one
INSERT INTO tasks (name, project_id, creator_id)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetProjectTask :one
SELECT *
FROM tasks
WHERE id = $1 AND project_id = $2;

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
WHERE project_id = $1;