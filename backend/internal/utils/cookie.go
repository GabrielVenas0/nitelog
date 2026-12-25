package utils

import (
	"backend/env"
	"net/http"
)

const SessionCookieName = "session_token"

// The server decides when a session expires; the cookie only has to outlive
// the 7-day limit set in sql/queries/sessions.sql.
const sessionCookieMaxAge = 7 * 24 * 3600

func GenerateAuthCookie(token string) *http.Cookie {
	return sessionCookie(token, sessionCookieMaxAge)
}

func GenerateLogoutCookie() *http.Cookie {
	return sessionCookie("", -1)
}

func sessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   env.Get("APP_ENV", "development") == "production",
		SameSite: http.SameSiteLaxMode,
	}
}
