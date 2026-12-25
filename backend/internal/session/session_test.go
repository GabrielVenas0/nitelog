package session_test

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"backend/internal/session"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func setup(t *testing.T) (*sql.DB, *session.Store, uuid.UUID, string) {
	t.Helper()
	db := dbtest.New(t)
	queries := database.New(db)
	user, err := queries.CreateUser(context.Background(), database.CreateUserParams{
		Username: "ana", Email: "ana@test", PasswordHash: "x", GlobalRole: "MEMBER",
		ApprovedAt: sql.NullTime{Time: time.Now(), Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	store := session.NewStore(queries)
	token, err := store.Create(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return db, store, user.ID, token
}

func TestUseReturnsTheOwner(t *testing.T) {
	_, store, userID, token := setup(t)
	got, err := store.Use(context.Background(), token)
	if err != nil || got != userID {
		t.Fatalf("Use = %v, %v; want %v", got, err, userID)
	}
}

func TestOnlyTheHashIsStored(t *testing.T) {
	db, _, _, token := setup(t)
	var stored []byte
	if err := db.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(token))
	if !bytes.Equal(stored, want[:]) {
		t.Error("stored value is not the SHA-256 of the token")
	}
}

func TestRejectedSessions(t *testing.T) {
	cases := map[string]string{
		"unused for 24 hours":        `UPDATE sessions SET last_used_at = NOW() - INTERVAL '24 hours'`,
		"older than 7 days, in use":  `UPDATE sessions SET expires_at = NOW(), last_used_at = NOW()`,
		"account deactivated":        `UPDATE users SET deactivated_at = NOW()`,
		"account not approved":       `UPDATE users SET approved_at = NULL`,
		"session deleted from table": `DELETE FROM sessions`,
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			db, store, _, token := setup(t)
			dbtest.Exec(t, db, change)
			if _, err := store.Use(context.Background(), token); !errors.Is(err, session.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}

	t.Run("unknown token", func(t *testing.T) {
		_, store, _, _ := setup(t)
		if _, err := store.Use(context.Background(), "made-up"); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("err = %v, want ErrInvalid", err)
		}
	})
}

func TestLimits(t *testing.T) {
	db, store, _, token := setup(t)

	var sevenDays bool
	if err := db.QueryRow(`SELECT expires_at = created_at + INTERVAL '7 days' FROM sessions`).Scan(&sevenDays); err != nil || !sevenDays {
		t.Errorf("session does not expire exactly 7 days after creation (err %v)", err)
	}

	dbtest.Exec(t, db, `UPDATE sessions SET last_used_at = NOW() - INTERVAL '23 hours'`)
	if _, err := store.Use(context.Background(), token); err != nil {
		t.Fatalf("session idle for 23 hours was rejected: %v", err)
	}
	var renewed, stillSevenDays bool
	err := db.QueryRow(`SELECT last_used_at > NOW() - INTERVAL '1 minute', expires_at = created_at + INTERVAL '7 days' FROM sessions`).Scan(&renewed, &stillSevenDays)
	if err != nil || !renewed || !stillSevenDays {
		t.Errorf("renewed = %v, 7-day limit kept = %v, err = %v", renewed, stillSevenDays, err)
	}
}

func TestCreateRemovesExpiredSessions(t *testing.T) {
	db, store, userID, _ := setup(t)
	dbtest.Exec(t, db, `UPDATE sessions SET expires_at = NOW()`)
	if _, err := store.Create(context.Background(), userID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Errorf("sessions = %d, %v; want 1", count, err)
	}
}
