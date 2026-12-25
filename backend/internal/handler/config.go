package handler

import (
	"backend/internal/database"
	"backend/internal/session"
	"database/sql"
)

type ApiConfig struct {
	DB       *database.Queries
	SqlDB    *sql.DB
	Sessions *session.Store
}
