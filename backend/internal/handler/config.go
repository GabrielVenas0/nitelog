package handler

import (
	"backend/internal/database"
	"context"
	"database/sql"
)

// IssueCreator cria uma issue no repositório informado e devolve a URL dela.
type IssueCreator interface {
	GitHubTaskSync(ctx context.Context, repoName, taskTitle, taskDescription string) (string, error)
}

type ApiConfig struct {
	DB     *database.Queries
	SqlDB  *sql.DB
	Issues IssueCreator
}
