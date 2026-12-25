-- +goose Up
ALTER TABLE tasks ADD COLUMN description TEXT NOT NULL DEFAULT '';

-- Each status is a column of the board. The API never set any other value, but
-- a task edited by hand would not appear in any column.
UPDATE tasks SET status = 'Não iniciado'
WHERE status NOT IN ('Não iniciado', 'Em andamento', 'Concluído');
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check
    CHECK (status IN ('Não iniciado', 'Em andamento', 'Concluído'));

-- +goose Down
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks DROP COLUMN description;
