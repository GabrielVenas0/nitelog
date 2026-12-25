package handler_test

import (
	"backend/internal/dbtest"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const bossLogin = `{"username":"boss","password":"admin-pass"}`

// newAdminServer returns a server with one NITE_ADMIN and the admin's session.
func newAdminServer(t *testing.T) (*sql.DB, http.Handler, *http.Cookie) {
	t.Helper()
	db, h := newServer(t)
	send(t, h, "POST", "/auth/register", `{"username":"boss","email":"boss@test","password":"admin-pass"}`, nil, http.StatusAccepted)
	dbtest.Exec(t, db, `UPDATE users SET approved_at = NOW(), global_role = 'NITE_ADMIN'`)
	return db, h, sessionCookie(t, send(t, h, "POST", "/auth/login", bossLogin, nil, http.StatusOK))
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: %v", rec.Body, err)
	}
	return v
}

type row struct{ ID, Email, Token string }

func list(t *testing.T, h http.Handler, path string, admin *http.Cookie) []row {
	t.Helper()
	return decode[[]row](t, send(t, h, "GET", path, "", admin, http.StatusOK))
}

func invite(t *testing.T, h http.Handler, admin *http.Cookie, email string) row {
	t.Helper()
	return decode[row](t, send(t, h, "POST", "/admin/invitations", `{"email":"`+email+`"}`, admin, http.StatusCreated))
}

func registerWith(token, username string) string {
	return `{"username":"` + username + `","email":"other@test","password":"segredo123","invitation_token":"` + token + `"}`
}

func TestRegistrationWaitsForApproval(t *testing.T) {
	_, h, admin := newAdminServer(t)

	rec := send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("an account waiting for approval received a cookie")
	}
	rec = send(t, h, "POST", "/auth/login", credentials, nil, http.StatusForbidden)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("login before approval set a cookie")
	}
	// Without the right password, the answer does not reveal the account's state.
	send(t, h, "POST", "/auth/login", `{"username":"ana","password":"errada"}`, nil, http.StatusUnauthorized)

	waiting := list(t, h, "/admin/registrations", admin)
	if len(waiting) != 1 || waiting[0].Email != "ana@test" {
		t.Fatalf("waiting = %v", waiting)
	}
	approve := "/admin/registrations/" + waiting[0].ID + "/approve"
	send(t, h, "POST", approve, "", admin, http.StatusNoContent)
	send(t, h, "POST", approve, "", admin, http.StatusNotFound)

	cookie := sessionCookie(t, send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK))
	if me := decode[map[string]string](t, send(t, h, "GET", "/auth/me", "", cookie, http.StatusOK)); me["global_role"] != "MEMBER" {
		t.Errorf("me = %v", me)
	}
	if waiting := list(t, h, "/admin/registrations", admin); len(waiting) != 0 {
		t.Errorf("still waiting: %v", waiting)
	}
}

func TestRejectRegistration(t *testing.T) {
	db, h, admin := newAdminServer(t)
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)
	id := list(t, h, "/admin/registrations", admin)[0].ID

	send(t, h, "DELETE", "/admin/registrations/"+id, "", admin, http.StatusNoContent)
	send(t, h, "POST", "/auth/login", credentials, nil, http.StatusUnauthorized)

	// The username and email are free again.
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)

	// An approved account cannot be deleted this way.
	var boss string
	if err := db.QueryRow(`SELECT id FROM users WHERE username = 'boss'`).Scan(&boss); err != nil {
		t.Fatal(err)
	}
	send(t, h, "DELETE", "/admin/registrations/"+boss, "", admin, http.StatusNotFound)

	// Neither can one that already has history.
	id = list(t, h, "/admin/registrations", admin)[0].ID
	dbtest.Exec(t, db, `WITH p AS (INSERT INTO projects (name) VALUES ('site') RETURNING id)
		INSERT INTO tasks (name, project_id, creator_id) SELECT 'task', p.id, $1 FROM p`, id)
	send(t, h, "DELETE", "/admin/registrations/"+id, "", admin, http.StatusConflict)
}

func TestInvitationCreatesAnApprovedAccountOnce(t *testing.T) {
	db, h, admin := newAdminServer(t)
	invitation := invite(t, h, admin, "ana@test")

	var stored []byte
	if err := db.QueryRow(`SELECT token_hash FROM invitations`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), invitation.Token) {
		t.Error("the token itself is stored")
	}
	if got := decode[row](t, send(t, h, "GET", "/auth/invitations/"+invitation.Token, "", nil, http.StatusOK)); got.Email != "ana@test" {
		t.Errorf("invitation is for %q", got.Email)
	}

	// A failed registration does not spend the invitation.
	send(t, h, "POST", "/auth/register", registerWith(invitation.Token, "boss"), nil, http.StatusConflict)

	cookie := sessionCookie(t, send(t, h, "POST", "/auth/register", registerWith(invitation.Token, "ana"), nil, http.StatusCreated))
	me := decode[map[string]string](t, send(t, h, "GET", "/auth/me", "", cookie, http.StatusOK))
	if me["email"] != "ana@test" || me["global_role"] != "MEMBER" {
		t.Errorf("me = %v; want the invited email and MEMBER", me)
	}

	send(t, h, "POST", "/auth/register", registerWith(invitation.Token, "bia"), nil, http.StatusNotFound)
	send(t, h, "GET", "/auth/invitations/"+invitation.Token, "", nil, http.StatusNotFound)
	if open := list(t, h, "/admin/invitations", admin); len(open) != 0 {
		t.Errorf("open invitations = %v", open)
	}
}

func TestInvitationsThatStopWorking(t *testing.T) {
	db, h, admin := newAdminServer(t)
	refused := func(token string) {
		t.Helper()
		send(t, h, "GET", "/auth/invitations/"+token, "", nil, http.StatusNotFound)
		send(t, h, "POST", "/auth/register", registerWith(token, "ana"), nil, http.StatusNotFound)
	}
	refused("made-up")

	// Inviting the same email again replaces the link.
	first := invite(t, h, admin, "ana@test")
	second := invite(t, h, admin, "Ana@test")
	refused(first.Token)
	open := list(t, h, "/admin/invitations", admin)
	if len(open) != 1 || open[0].ID != second.ID || open[0].Token != "" {
		t.Errorf("open invitations = %v", open)
	}

	send(t, h, "DELETE", "/admin/invitations/"+second.ID, "", admin, http.StatusNoContent)
	refused(second.Token)

	third := invite(t, h, admin, "ana@test")
	dbtest.Exec(t, db, `UPDATE invitations SET expires_at = NOW()`)
	refused(third.Token)
	// An expired invitation does not stop a new one.
	invite(t, h, admin, "ana@test")

	send(t, h, "POST", "/admin/invitations", `{"email":"BOSS@test"}`, admin, http.StatusConflict)
	send(t, h, "POST", "/admin/invitations", `{"email":"not an email"}`, admin, http.StatusBadRequest)
}

func TestOnlyAdminsManageAccounts(t *testing.T) {
	db, h, _ := newAdminServer(t)
	send(t, h, "POST", "/auth/register", credentials, nil, http.StatusAccepted)
	dbtest.Exec(t, db, `UPDATE users SET approved_at = NOW()`)
	member := sessionCookie(t, send(t, h, "POST", "/auth/login", credentials, nil, http.StatusOK))

	const id = "00000000-0000-0000-0000-000000000001"
	for _, route := range [][2]string{
		{"GET", "/admin/registrations"},
		{"POST", "/admin/registrations/" + id + "/approve"},
		{"DELETE", "/admin/registrations/" + id},
		{"GET", "/admin/users"},
		{"PUT", "/admin/users/" + id + "/role"},
		{"POST", "/admin/users/" + id + "/deactivate"},
		{"POST", "/admin/users/" + id + "/reactivate"},
		{"GET", "/admin/invitations"},
		{"POST", "/admin/invitations"},
		{"DELETE", "/admin/invitations/" + id},
	} {
		send(t, h, route[0], route[1], `{"email":"bia@test"}`, member, http.StatusForbidden)
		send(t, h, route[0], route[1], `{"email":"bia@test"}`, nil, http.StatusUnauthorized)
	}
}

func TestRegisterValidation(t *testing.T) {
	_, h := newServer(t)
	for name, body := range map[string]string{
		"password of 7":  `{"username":"ana","email":"ana@test","password":"1234567"}`,
		"blank username": `{"username":" ","email":"ana@test","password":"12345678"}`,
		"invalid email":  `{"username":"ana","email":"ana","password":"12345678"}`,
	} {
		t.Run(name, func(t *testing.T) {
			send(t, h, "POST", "/auth/register", body, nil, http.StatusBadRequest)
		})
	}
	send(t, h, "POST", "/auth/register", `{"username":"ana","email":"ana@test","password":"12345678"}`, nil, http.StatusAccepted)
}
