// Package session implements the server-side sessions described in docs/AUTH.md.
// The browser holds a random token; the database holds only its SHA-256 hash.
package session

import (
	"backend/internal/database"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"

	"github.com/google/uuid"
)

const tokenBytes = 32

// ErrInvalid means the session is unknown or expired, or its account is deactivated.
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

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	err := s.db.CreateSession(ctx, database.CreateSessionParams{
		TokenHash: hash(token),
		UserID:    userID,
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// Use returns the user behind the token and renews the idle window.
func (s *Store) Use(ctx context.Context, token string) (uuid.UUID, error) {
	userID, err := s.db.UseSession(ctx, hash(token))
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, ErrInvalid
	}
	return userID, err
}

// Delete ends the session. Deleting an unknown session is not an error.
func (s *Store) Delete(ctx context.Context, token string) error {
	return s.db.DeleteSession(ctx, hash(token))
}

func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
