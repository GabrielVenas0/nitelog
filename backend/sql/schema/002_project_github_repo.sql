-- Nome do repositório (dentro da conta GITHUB_OWNER) que recebe as issues do projeto.
-- NULL = projeto sem repositório: nenhuma issue é criada.
ALTER TABLE projects ADD COLUMN IF NOT EXISTS github_repo TEXT;
