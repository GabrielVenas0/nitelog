package database

import (
	"backend/sql/schema"
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

// Migrate applies every pending migration in sql/schema.
func Migrate(ctx context.Context, db *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, schema.FS)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
