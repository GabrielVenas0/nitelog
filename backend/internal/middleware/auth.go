package middleware

import (
	"backend/internal/session"
	"backend/internal/utils"
	"context"
	"errors"
	"log"
	"net/http"
)

type contextKey string

const UserIDKey contextKey = "userID"

// NewAuthMiddleware lets a request through only with a valid session of an
// active account, and puts the user's ID in the request context.
func NewAuthMiddleware(sessions *session.Store) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(utils.SessionCookieName)
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			userID, err := sessions.Use(r.Context(), cookie.Value)
			if errors.Is(err, session.ErrInvalid) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if err != nil {
				log.Printf("failed to check session: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, userID.String())
			next.ServeHTTP(w, r.WithContext(ctx))
		}
	}
}
