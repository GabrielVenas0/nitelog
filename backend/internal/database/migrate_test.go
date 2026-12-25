package database_test

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"backend/sql/schema"
	"context"
	"errors"
	"testing"

	"github.com/lib/pq"
	"github.com/pressly/goose/v3"
)

func TestMigrationsCanBeRepeatedAndReverted(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("second run: %v", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, schema.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("up after down: %v", err)
	}
}

func TestSchemaRules(t *testing.T) {
	db := dbtest.New(t)
	const (
		user    = "00000000-0000-0000-0000-000000000001"
		project = "00000000-0000-0000-0000-000000000002"
	)
	dbtest.Exec(t, db, `INSERT INTO users (id, username, email, password_hash) VALUES ($1, 'ana', 'ana@test', 'x')`, user)
	dbtest.Exec(t, db, `INSERT INTO projects (id, name) VALUES ($1, 'site')`, project)
	dbtest.Exec(t, db, `INSERT INTO projects_members VALUES ($1, $2, 'MEMBER', 'ACTIVE')`, project, user)

	var role, visibility string
	if err := db.QueryRow(`SELECT global_role FROM users`).Scan(&role); err != nil || role != "GUEST" {
		t.Errorf("default global_role = %q, %v; want GUEST", role, err)
	}
	if err := db.QueryRow(`SELECT visibility FROM projects`).Scan(&visibility); err != nil || visibility != "PRIVATE" {
		t.Errorf("default visibility = %q, %v; want PRIVATE", visibility, err)
	}

	const (
		check      = "23514"
		foreignKey = "23503"
		unique     = "23505"
	)
	rejected := []struct {
		name, query string
		code        string
	}{
		{"unknown global role", `UPDATE users SET global_role = 'Admin'`, check},
		{"unknown visibility", `UPDATE projects SET visibility = 'HIDDEN'`, check},
		{"unknown project role", `UPDATE projects_members SET role = 'admin'`, check},
		{"unknown membership status", `UPDATE projects_members SET status = 'BANNED'`, check},
		{"duplicate project name", `INSERT INTO projects (name) VALUES ('site')`, unique},
		{"deleting a user with history", `DELETE FROM users`, foreignKey},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.Exec(tc.query)
			var pqErr *pq.Error
			if !errors.As(err, &pqErr) || string(pqErr.Code) != tc.code {
				t.Errorf("got %v, want Postgres error %s", err, tc.code)
			}
		})
	}
}
