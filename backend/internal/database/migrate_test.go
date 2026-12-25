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
	dbtest.Exec(t, db, `INSERT INTO projects_members (project_id, user_id, role, status) VALUES ($1, $2, 'MEMBER', 'ACTIVE')`, project, user)

	var role, visibility string
	if err := db.QueryRow(`SELECT global_role FROM users`).Scan(&role); err != nil || role != "MEMBER" {
		t.Errorf("default global_role = %q, %v; want MEMBER", role, err)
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
		{"guest as an account role", `UPDATE users SET global_role = 'GUEST'`, check},
		{"unknown visibility", `UPDATE projects SET visibility = 'HIDDEN'`, check},
		{"unknown project role", `UPDATE projects_members SET role = 'admin'`, check},
		{"guest as a project role", `UPDATE projects_members SET role = 'GUEST'`, check},
		{"unknown membership status", `UPDATE projects_members SET status = 'BANNED'`, check},
		{"duplicate project name", `INSERT INTO projects (name) VALUES ('site')`, unique},
		{"unknown task status", `INSERT INTO tasks (name, project_id, status) SELECT 'x', id, 'Feito' FROM projects`, check},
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

// Accounts from before registration was closed: a guest was never approved, so
// it has to wait, and the others keep working.
func TestCloseRegistrationKeepsExistingAccounts(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, schema.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"GUEST", "MEMBER", "NITE_ADMIN"} {
		dbtest.Exec(t, db, `INSERT INTO users (username, email, password_hash, global_role) VALUES ($1::text, $1::text, 'x', $1::text)`, role)
	}
	dbtest.Exec(t, db, `INSERT INTO sessions (token_hash, user_id, expires_at) SELECT sha256(username::bytea), id, NOW() + INTERVAL '1 day' FROM users`)

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	for username, want := range map[string]struct {
		role     string
		approved bool
		sessions int
	}{
		"GUEST":      {"MEMBER", false, 0},
		"MEMBER":     {"MEMBER", true, 1},
		"NITE_ADMIN": {"NITE_ADMIN", true, 1},
	} {
		var role string
		var approved bool
		var sessions int
		err := db.QueryRow(`SELECT global_role, approved_at IS NOT NULL, (SELECT count(*) FROM sessions WHERE user_id = users.id)
			FROM users WHERE username = $1`, username).Scan(&role, &approved, &sessions)
		if err != nil {
			t.Fatal(err)
		}
		if role != want.role || approved != want.approved || sessions != want.sessions {
			t.Errorf("%s became %s, approved %v, %d sessions; want %+v", username, role, approved, sessions, want)
		}
	}
}

// A project guest could only read, so losing the role must not give write access.
func TestProjectGuestsWaitForReview(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, schema.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 4); err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, db, `INSERT INTO projects (name) VALUES ('site')`)
	statuses := map[string]string{"ACTIVE": "PENDING", "LEFT": "LEFT", "REMOVED": "REMOVED"}
	for before := range statuses {
		dbtest.Exec(t, db, `INSERT INTO users (username, email, password_hash) VALUES ($1::text, $1::text, 'x')`, before)
		dbtest.Exec(t, db, `INSERT INTO projects_members (project_id, user_id, role, status)
			SELECT p.id, u.id, 'GUEST', u.username FROM projects p, users u WHERE u.username = $1`, before)
	}

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	for before, want := range statuses {
		var role, status string
		var removed bool
		err := db.QueryRow(`SELECT pm.role, pm.status, pm.removed_at IS NOT NULL
			FROM projects_members pm JOIN users u ON u.id = pm.user_id WHERE u.username = $1`, before).Scan(&role, &status, &removed)
		if err != nil {
			t.Fatal(err)
		}
		if role != "MEMBER" || status != want || removed != (want == "REMOVED") {
			t.Errorf("%s guest became %s %s, removed %v", before, status, role, removed)
		}
	}
}
