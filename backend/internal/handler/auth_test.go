package handler_test

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"backend/internal/handler"
	"backend/internal/middleware"
	"backend/internal/session"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const credentials = `{"username":"ana","email":"ana@test","password":"segredo123"}`

func newServer(t *testing.T) (*sql.DB, http.Handler) {
	t.Helper()
	db := dbtest.New(t)
	queries := database.New(db)
	api := handler.ApiConfig{DB: queries, SqlDB: db, Sessions: session.NewStore(queries), Limits: handler.NewLimits()}
	auth := middleware.NewAuthMiddleware(api.Sessions)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/register", api.Register)
	mux.HandleFunc("POST /auth/login", api.Login)
	mux.HandleFunc("POST /auth/logout", api.Logout)
	mux.HandleFunc("GET /auth/me", auth(api.GetMe))
	mux.HandleFunc("GET /auth/invitations/{token}", api.GetInvitation)
	mux.HandleFunc("GET /admin/registrations", auth(api.RequireAdmin(api.ListRegistrations)))
	mux.HandleFunc("POST /admin/registrations/{id}/approve", auth(api.RequireAdmin(api.ApproveRegistration)))
	mux.HandleFunc("DELETE /admin/registrations/{id}", auth(api.RequireAdmin(api.RejectRegistration)))
	mux.HandleFunc("GET /admin/users", auth(api.RequireAdmin(api.ListAccounts)))
	mux.HandleFunc("PUT /admin/users/{id}/role", auth(api.RequireAdmin(api.UpdateGlobalRole)))
	mux.HandleFunc("POST /admin/users/{id}/deactivate", auth(api.RequireAdmin(api.DeactivateAccount)))
	mux.HandleFunc("POST /admin/users/{id}/reactivate", auth(api.RequireAdmin(api.ReactivateAccount)))
	mux.HandleFunc("GET /admin/invitations", auth(api.RequireAdmin(api.ListInvitations)))
	mux.HandleFunc("POST /admin/invitations", auth(api.RequireAdmin(api.CreateInvitation)))
	mux.HandleFunc("DELETE /admin/invitations/{id}", auth(api.RequireAdmin(api.RevokeInvitation)))
	mux.HandleFunc("POST /projects", auth(api.CreateProject))
	return db, mux
}

func send(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d %s; want %d", method, path, rec.Code, rec.Body, wantStatus)
	}
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session_token" {
			return c
		}
	}
	t.Fatal("no session cookie in the response")
	return nil
}

// signUp registers ana, approves the account and logs in.
func signUp(t *testing.T, db *sql.DB, h http.Handler) *http.Cookie {
	t.Helper()
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)
	dbtest.Exec(t, db, `UPDATE users SET approved_at = NOW()`)
	return sessionCookie(t, send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK))
}

func TestLoginStartsASession(t *testing.T) {
	db, h := newServer(t)
	cookie := signUp(t, db, h)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Errorf("unexpected development cookie: %v", cookie)
	}

	var me map[string]string
	rec := send(t, h, "GET", "/auth/me", "", cookie, http.StatusOK)
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me["username"] != "ana" || me["global_role"] != "MEMBER" {
		t.Errorf("me = %v", me)
	}
}

func TestCookieIsSecureInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	db, h := newServer(t)
	if c := signUp(t, db, h); !c.Secure {
		t.Error("cookie is not Secure")
	}
}

func TestRequestsWithoutAValidSessionAreRejected(t *testing.T) {
	_, h := newServer(t)
	send(t, h, "GET", "/auth/me", "", nil, http.StatusUnauthorized)
	send(t, h, "GET", "/auth/me", "", &http.Cookie{Name: "session_token", Value: "made-up"}, http.StatusUnauthorized)
}

func TestLogoutEndsOnlyTheCurrentSession(t *testing.T) {
	db, h := newServer(t)
	first := signUp(t, db, h)
	second := sessionCookie(t, send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK))

	cleared := sessionCookie(t, send(t, h, "POST", "/auth/logout", "", first, http.StatusOK))
	if cleared.MaxAge >= 0 {
		t.Errorf("logout did not clear the cookie: %v", cleared)
	}
	send(t, h, "GET", "/auth/me", "", first, http.StatusUnauthorized)
	send(t, h, "GET", "/auth/me", "", second, http.StatusOK)

	// An already ended session can still log out.
	send(t, h, "POST", "/auth/logout", "", first, http.StatusOK)
}

func TestDeactivatedAccount(t *testing.T) {
	db, h := newServer(t)
	cookie := signUp(t, db, h)
	dbtest.Exec(t, db, `UPDATE users SET deactivated_at = NOW()`)

	send(t, h, "GET", "/auth/me", "", cookie, http.StatusUnauthorized)
	rec := send(t, h, "POST", "/auth/login", credentials, nil, http.StatusForbidden)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("deactivated account received a cookie")
	}
	// Without the right password, the answer does not reveal the account's state.
	send(t, h, "POST", "/auth/login", `{"username":"ana","password":"errada"}`, nil, http.StatusUnauthorized)
}

func TestProjectCreatorBecomesActiveManager(t *testing.T) {
	db, h := newServer(t)
	cookie := signUp(t, db, h)
	send(t, h, "POST", "/projects", `{"name":"site"}`, cookie, http.StatusCreated)

	var role, status string
	if err := db.QueryRow(`SELECT role, status FROM projects_members`).Scan(&role, &status); err != nil {
		t.Fatal(err)
	}
	if role != "PROJECT_MANAGER" || status != "ACTIVE" {
		t.Errorf("creator is %s/%s", role, status)
	}
}
