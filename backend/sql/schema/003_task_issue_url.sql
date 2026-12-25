-- +goose Up
-- NULL while the task has no GitHub issue.
ALTER TABLE tasks ADD COLUMN issue_url TEXT;

-- +goose Down
ALTER TABLE tasks DROP COLUMN issue_url;
