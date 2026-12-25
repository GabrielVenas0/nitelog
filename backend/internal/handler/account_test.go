package handler_test

import (
	"backend/internal/dbtest"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func accountID(t *testing.T, db *sql.DB, username string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT id FROM users WHERE username = $1`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// addAna creates an approved member and returns the path of the account and a session.
func addAna(t *testing.T, db *sql.DB, h http.Handler) (string, *http.Cookie) {
	t.Helper()
	cookie := signUp(t, db, h)
	return "/admin/users/" + accountID(t, db, "ana"), cookie
}

func TestDeactivateAndReactivate(t *testing.T) {
	db, h, admin := newAdminServer(t)
	ana, cookie := addAna(t, db, h)

	send(t, h, "POST", ana+"/deactivate", "", admin, http.StatusNoContent)
	send(t, h, "GET", "/auth/me", "", cookie, http.StatusUnauthorized)
	send(t, h, "POST", "/auth/login", credentials, nil, http.StatusForbidden)
	send(t, h, "POST", ana+"/deactivate", "", admin, http.StatusNotFound)
	send(t, h, "PUT", ana+"/role", `{"global_role":"NITE_ADMIN"}`, admin, http.StatusNotFound)

	type account struct {
		Username    string
		Deactivated bool
	}
	accounts := decode[[]account](t, send(t, h, "GET", "/admin/users", "", admin, http.StatusOK))
	if len(accounts) != 2 || accounts[0] != (account{"ana", true}) || accounts[1] != (account{"boss", false}) {
		t.Errorf("accounts = %v", accounts)
	}

	send(t, h, "POST", ana+"/reactivate", "", admin, http.StatusNoContent)
	// The old session stays deleted, so the person logs in again.
	send(t, h, "GET", "/auth/me", "", cookie, http.StatusUnauthorized)
	send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK)
	send(t, h, "POST", ana+"/reactivate", "", admin, http.StatusNotFound)
}

func TestUpdateGlobalRole(t *testing.T) {
	db, h, admin := newAdminServer(t)
	ana, cookie := addAna(t, db, h)

	send(t, h, "PUT", ana+"/role", `{"global_role":"GUEST"}`, admin, http.StatusBadRequest)
	send(t, h, "GET", "/admin/users", "", cookie, http.StatusForbidden)
	send(t, h, "PUT", ana+"/role", `{"global_role":"NITE_ADMIN"}`, admin, http.StatusNoContent)
	send(t, h, "GET", "/admin/users", "", cookie, http.StatusOK)
	send(t, h, "PUT", ana+"/role", `{"global_role":"MEMBER"}`, admin, http.StatusNoContent)
	send(t, h, "GET", "/admin/users", "", cookie, http.StatusForbidden)
}

func TestAccountsWaitingForApprovalCannotBeChanged(t *testing.T) {
	db, h, admin := newAdminServer(t)
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)
	ana := "/admin/users/" + accountID(t, db, "ana")
	send(t, h, "PUT", ana+"/role", `{"global_role":"NITE_ADMIN"}`, admin, http.StatusNotFound)
	send(t, h, "POST", ana+"/deactivate", "", admin, http.StatusNotFound)
}

func TestAnAdminAlwaysRemains(t *testing.T) {
	db, h, boss := newAdminServer(t)
	bossPath := "/admin/users/" + accountID(t, db, "boss")
	send(t, h, "POST", bossPath+"/deactivate", "", boss, http.StatusConflict)
	send(t, h, "PUT", bossPath+"/role", `{"global_role":"MEMBER"}`, boss, http.StatusConflict)

	// Two admins who remove each other at the same moment: only one succeeds.
	anaPath, ana := addAna(t, db, h)
	for range 10 {
		dbtest.Exec(t, db, `UPDATE users SET global_role = 'NITE_ADMIN'`)
		var wg sync.WaitGroup
		for path, cookie := range map[string]*http.Cookie{bossPath: ana, anaPath: boss} {
			wg.Go(func() {
				req := httptest.NewRequest("PUT", path+"/role", strings.NewReader(`{"global_role":"MEMBER"}`))
				req.AddCookie(cookie)
				h.ServeHTTP(httptest.NewRecorder(), req)
			})
		}
		wg.Wait()

		var admins int
		if err := db.QueryRow(`SELECT count(*) FROM users WHERE global_role = 'NITE_ADMIN'`).Scan(&admins); err != nil {
			t.Fatal(err)
		}
		if admins != 1 {
			t.Fatalf("%d admins left, want 1", admins)
		}
	}
}

func TestLoginLimit(t *testing.T) {
	db, h := newServer(t)
	signUp(t, db, h)

	// Correct logins do not count.
	for range 12 {
		send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK)
	}

	const wrong = `{"username":"ana","password":"errada"}`
	for range 10 {
		send(t, h, "POST", "/auth/login", wrong, nil, http.StatusUnauthorized)
	}
	rec := send(t, h, "POST", "/auth/login", credentials, nil, http.StatusTooManyRequests)
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}

	// Another account, or the same one from another address, is not blocked.
	send(t, h, "POST", "/auth/login", `{"username":"bia","password":"errada"}`, nil, http.StatusUnauthorized)
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(credentials))
	req.RemoteAddr = "198.51.100.7:1234"
	other := httptest.NewRecorder()
	h.ServeHTTP(other, req)
	if other.Code != http.StatusOK {
		t.Errorf("login from another address = %d", other.Code)
	}
}

func TestRegistrationLimit(t *testing.T) {
	_, h := newServer(t)
	for range 30 {
		send(t, h, "POST", "/auth/register", `{}`, nil, http.StatusBadRequest)
	}
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusTooManyRequests)
}
