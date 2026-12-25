// Package session implements the server-side sessions described in docs/AUTH.md.
// The browser holds a random token; the database holds only its SHA-256 hash.
package session

import (
	"backend/internal/database"
	"backend/internal/token"
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

// ErrInvalid means the session is unknown or expired, or its account is
// deactivated or not approved yet.
var ErrInvalid = errors.New("invalid session")

type Store struct {
	db *database.Queries
}

func NewStore(db *database.Queries) *Store {
	return &Store{db: db}
}

// Create starts a session for the user and returns the token for the cookie.
func (s *Store) Create(ctx context.Context, userID uuid.UUID) (string, error) {
	if err := s.db.DeleteExpiredSessions(ctx); err != nil {
		return "", err
	}

	newToken, err := token.New()
	if err != nil {
		return "", err
	}

	err = s.db.CreateSession(ctx, database.CreateSessionParams{
		TokenHash: token.Hash(newToken),
		UserID:    userID,
	})
	if err != nil {
		return "", err
	}
	return newToken, nil
}

// Use returns the user behind the token and renews the idle window.
func (s *Store) Use(ctx context.Context, sessionToken string) (uuid.UUID, error) {
	userID, err := s.db.UseSession(ctx, token.Hash(sessionToken))
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, ErrInvalid
	}
	return userID, err
}

// Delete ends the session. Deleting an unknown session is not an error.
func (s *Store) Delete(ctx context.Context, sessionToken string) error {
	return s.db.DeleteSession(ctx, token.Hash(sessionToken))
}
