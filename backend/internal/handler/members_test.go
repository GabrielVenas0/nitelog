package handler

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: %v", rec.Body, err)
	}
	return v
}

func TestListProjectMembers(t *testing.T) {
	f := newFixture(t)
	dbtest.Exec(t, f.api.SqlDB, "UPDATE users SET deactivated_at = NOW() WHERE id = $1", f.otherMember)

	active := []string{"manager ACTIVE", "member ACTIVE"}
	all := []string{"invited INVITED", "manager ACTIVE", "member ACTIVE", "pending PENDING"}
	tests := []struct {
		name    string
		user    uuid.UUID
		project database.Project
		status  int
		want    []string
	}{
		{"nite admin", f.niteAdmin, f.private, http.StatusOK, all},
		{"manager", f.manager, f.private, http.StatusOK, all},
		{"member", f.member, f.private, http.StatusOK, active},
		{"pending", f.pending, f.private, http.StatusNotFound, nil},
		{"removed", f.removed, f.private, http.StatusNotFound, nil},
		{"outsider", f.outsider, f.private, http.StatusNotFound, nil},
		{"public, outsider", f.outsider, f.public, http.StatusOK, active},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := f.do(tt.user, "GET", "/projects/"+tt.project.ID.String()+"/members", "")
			expectStatus(t, rec, tt.status)
			if tt.status != http.StatusOK {
				return
			}
			var got []string
			for _, m := range decodeBody[[]database.ListProjectMembersRow](t, rec) {
				got = append(got, m.Username+" "+m.Status)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("members = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUpdateProjectVisibility(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name    string
		user    uuid.UUID
		project database.Project
		body    string
		want    int
	}{
		{"member", f.member, f.private, `{"visibility":"PUBLIC"}`, http.StatusForbidden},
		{"public, outsider", f.outsider, f.public, `{"visibility":"PRIVATE"}`, http.StatusForbidden},
		{"outsider", f.outsider, f.private, `{"visibility":"PUBLIC"}`, http.StatusNotFound},
		{"unknown value", f.manager, f.private, `{"visibility":"HIDDEN"}`, http.StatusBadRequest},
		{"empty value", f.manager, f.private, `{}`, http.StatusBadRequest},
		{"manager", f.manager, f.private, `{"visibility":"PUBLIC"}`, http.StatusOK},
		{"nite admin", f.niteAdmin, f.public, `{"visibility":"PRIVATE"}`, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectStatus(t, f.do(tt.user, "PUT", "/projects/"+tt.project.ID.String()+"/visibility", tt.body), tt.want)
		})
	}

	// The outsider now sees the project that became public, and only that one.
	expectStatus(t, f.do(f.outsider, "GET", "/projects/"+f.private.ID.String(), ""), http.StatusOK)
	expectStatus(t, f.do(f.outsider, "GET", "/projects/"+f.public.ID.String(), ""), http.StatusNotFound)
}

func TestCreateProjectVisibility(t *testing.T) {
	f := newFixture(t)

	for body, want := range map[string]string{
		`{"name":"no choice"}`:                          "PRIVATE",
		`{"name":"chose public","visibility":"PUBLIC"}`: "PUBLIC",
	} {
		rec := f.do(f.outsider, "POST", "/projects", body)
		expectStatus(t, rec, http.StatusCreated)
		if got := decodeBody[database.Project](t, rec); got.Visibility != want || got.ID == uuid.Nil {
			t.Errorf("%s created %+v, want %s", body, got, want)
		}
	}
	expectStatus(t, f.do(f.outsider, "POST", "/projects", `{"name":"wrong","visibility":"HIDDEN"}`), http.StatusBadRequest)
}

func TestProjectShowsWhatTheCallerMayDo(t *testing.T) {
	f := newFixture(t)

	for name, tt := range map[string]struct {
		user         uuid.UUID
		role         string
		edit, manage bool
	}{
		"nite admin": {f.niteAdmin, "", true, true},
		"manager":    {f.manager, "PROJECT_MANAGER", true, true},
		"member":     {f.member, "MEMBER", true, false},
		"left":       {f.left, "", false, false},
		"outsider":   {f.outsider, "", false, false},
	} {
		got := decodeBody[projectRes](t, f.do(tt.user, "GET", "/projects/"+f.public.ID.String(), ""))
		if got.ID != f.public.ID || got.ProjectRole != tt.role || got.CanEditTasks != tt.edit || got.CanManage != tt.manage {
			t.Errorf("%s sees %+v", name, got)
		}
	}
}

// membership returns "ROLE STATUS", or "" when the user has no membership.
func (f *fixture) membership(t *testing.T, project database.Project, user uuid.UUID) string {
	t.Helper()
	var role, status string
	err := f.api.SqlDB.QueryRow("SELECT role, status FROM projects_members WHERE project_id = $1 AND user_id = $2",
		project.ID, user).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return role + " " + status
}

func projectPath(project database.Project, suffix string) string {
	return "/projects/" + project.ID.String() + suffix
}

// Every change a person can make to their own membership, from every status.
func TestOwnMembership(t *testing.T) {
	const (
		join    = "POST /join"
		leave   = "POST /leave"
		decline = "DELETE /invitation"
		cancel  = "DELETE /request"
	)
	people := map[string]func(*fixture) uuid.UUID{
		"outsider":   func(f *fixture) uuid.UUID { return f.outsider },
		"left":       func(f *fixture) uuid.UUID { return f.left },
		"removed":    func(f *fixture) uuid.UUID { return f.removed },
		"invited":    func(f *fixture) uuid.UUID { return f.invited },
		"pending":    func(f *fixture) uuid.UUID { return f.pending },
		"member":     func(f *fixture) uuid.UUID { return f.member },
		"manager":    func(f *fixture) uuid.UUID { return f.manager },
		"nite admin": func(f *fixture) uuid.UUID { return f.niteAdmin },
	}
	tests := []struct {
		person, action, visibility string
		status                     int
		want                       string
	}{
		{"outsider", join, "PUBLIC", 204, "MEMBER ACTIVE"},
		{"outsider", join, "PRIVATE", 204, "MEMBER PENDING"},
		// A former manager comes back as a member.
		{"left", join, "PUBLIC", 204, "MEMBER ACTIVE"},
		{"left", join, "PRIVATE", 204, "MEMBER PENDING"},
		{"removed", join, "PUBLIC", 403, "PROJECT_MANAGER REMOVED"},
		{"removed", join, "PRIVATE", 403, "PROJECT_MANAGER REMOVED"},
		{"invited", join, "PUBLIC", 204, "MEMBER ACTIVE"},
		{"invited", join, "PRIVATE", 204, "MEMBER ACTIVE"},
		{"pending", join, "PUBLIC", 204, "MEMBER ACTIVE"},
		{"pending", join, "PRIVATE", 409, "PROJECT_MANAGER PENDING"},
		{"member", join, "PRIVATE", 409, "MEMBER ACTIVE"},
		{"nite admin", join, "PRIVATE", 204, "MEMBER ACTIVE"},

		{"member", leave, "PRIVATE", 204, "MEMBER LEFT"},
		{"manager", leave, "PRIVATE", 409, "PROJECT_MANAGER ACTIVE"},
		{"pending", leave, "PRIVATE", 404, "PROJECT_MANAGER PENDING"},
		{"removed", leave, "PRIVATE", 404, "PROJECT_MANAGER REMOVED"},

		{"invited", decline, "PRIVATE", 204, ""},
		{"pending", decline, "PRIVATE", 404, "PROJECT_MANAGER PENDING"},
		{"member", decline, "PRIVATE", 404, "MEMBER ACTIVE"},
		{"pending", cancel, "PRIVATE", 204, ""},
		{"member", cancel, "PRIVATE", 404, "MEMBER ACTIVE"},
	}
	for _, tt := range tests {
		t.Run(tt.person+" "+tt.action+" "+tt.visibility, func(t *testing.T) {
			f := newFixture(t)
			project := f.private
			if tt.visibility == "PUBLIC" {
				project = f.public
			}
			user := people[tt.person](f)
			method, suffix, _ := strings.Cut(tt.action, " ")
			expectStatus(t, f.do(user, method, projectPath(project, suffix), ""), tt.status)
			if got := f.membership(t, project, user); got != tt.want {
				t.Errorf("membership = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInviteMember(t *testing.T) {
	tests := []struct {
		username string
		status   int
		user     func(*fixture) uuid.UUID
		want     string
	}{
		{" outsider ", 204, func(f *fixture) uuid.UUID { return f.outsider }, "MEMBER INVITED"},
		{"left", 204, func(f *fixture) uuid.UUID { return f.left }, "MEMBER INVITED"},
		{"removed", 204, func(f *fixture) uuid.UUID { return f.removed }, "MEMBER INVITED"},
		{"pending", 204, func(f *fixture) uuid.UUID { return f.pending }, "MEMBER ACTIVE"},
		{"invited", 409, func(f *fixture) uuid.UUID { return f.invited }, "PROJECT_MANAGER INVITED"},
		{"member", 409, func(f *fixture) uuid.UUID { return f.member }, "MEMBER ACTIVE"},
		{"nobody", 404, func(f *fixture) uuid.UUID { return f.unknown }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.username, func(t *testing.T) {
			f := newFixture(t)
			rec := f.do(f.manager, "POST", projectPath(f.private, "/invitations"), `{"username":"`+tt.username+`"}`)
			expectStatus(t, rec, tt.status)
			if got := f.membership(t, f.private, tt.user(f)); got != tt.want {
				t.Errorf("membership = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("accounts that cannot be used", func(t *testing.T) {
		f := newFixture(t)
		for _, change := range []string{"approved_at = NULL", "approved_at = NOW(), deactivated_at = NOW()"} {
			dbtest.Exec(t, f.api.SqlDB, "UPDATE users SET "+change+" WHERE id = $1", f.outsider)
			rec := f.do(f.manager, "POST", projectPath(f.private, "/invitations"), `{"username":"outsider"}`)
			expectStatus(t, rec, http.StatusNotFound)
		}
	})
}

// Declining or cancelling an invitation must not let a removed person back in
// without another one.
func TestInvitationDoesNotEraseRemoval(t *testing.T) {
	f := newFixture(t)
	invite := func() {
		t.Helper()
		expectStatus(t, f.do(f.manager, "POST", projectPath(f.public, "/invitations"), `{"username":"member"}`), http.StatusNoContent)
	}
	join := func(want int) {
		t.Helper()
		expectStatus(t, f.do(f.member, "POST", projectPath(f.public, "/join"), ""), want)
	}
	remove := func() {
		t.Helper()
		expectStatus(t, f.do(f.manager, "DELETE", projectPath(f.public, "/members/"+f.member.String()), ""), http.StatusNoContent)
	}

	remove()
	join(http.StatusForbidden)

	invite()
	expectStatus(t, f.do(f.member, "DELETE", projectPath(f.public, "/invitation"), ""), http.StatusNoContent)
	join(http.StatusForbidden)

	invite()
	expectStatus(t, f.do(f.manager, "DELETE", projectPath(f.public, "/invitations/"+f.member.String()), ""), http.StatusNoContent)
	join(http.StatusForbidden)

	// Accepting one clears the removal, so leaving later is an ordinary exit.
	invite()
	join(http.StatusNoContent)
	expectStatus(t, f.do(f.member, "POST", projectPath(f.public, "/leave"), ""), http.StatusNoContent)
	join(http.StatusNoContent)
}

func TestManageMembers(t *testing.T) {
	tests := []struct {
		name, method, suffix, body string
		target                     func(*fixture) uuid.UUID
		status                     int
		want                       string
	}{
		{"approve", "POST", "/requests/{}/approve", "", func(f *fixture) uuid.UUID { return f.pending }, 204, "MEMBER ACTIVE"},
		{"approve someone who did not ask", "POST", "/requests/{}/approve", "", func(f *fixture) uuid.UUID { return f.removed }, 404, "PROJECT_MANAGER REMOVED"},
		{"reject", "DELETE", "/requests/{}", "", func(f *fixture) uuid.UUID { return f.pending }, 204, ""},
		{"reject a member", "DELETE", "/requests/{}", "", func(f *fixture) uuid.UUID { return f.member }, 404, "MEMBER ACTIVE"},
		{"cancel invitation", "DELETE", "/invitations/{}", "", func(f *fixture) uuid.UUID { return f.invited }, 204, ""},
		{"promote", "PUT", "/members/{}/role", `{"role":"PROJECT_MANAGER"}`, func(f *fixture) uuid.UUID { return f.member }, 204, "PROJECT_MANAGER ACTIVE"},
		{"guest is not a role", "PUT", "/members/{}/role", `{"role":"GUEST"}`, func(f *fixture) uuid.UUID { return f.member }, 400, "MEMBER ACTIVE"},
		{"promote someone invited", "PUT", "/members/{}/role", `{"role":"PROJECT_MANAGER"}`, func(f *fixture) uuid.UUID { return f.left }, 404, "PROJECT_MANAGER LEFT"},
		{"demote the last manager", "PUT", "/members/{}/role", `{"role":"MEMBER"}`, func(f *fixture) uuid.UUID { return f.manager }, 409, "PROJECT_MANAGER ACTIVE"},
		{"remove", "DELETE", "/members/{}", "", func(f *fixture) uuid.UUID { return f.member }, 204, "MEMBER REMOVED"},
		{"remove yourself", "DELETE", "/members/{}", "", func(f *fixture) uuid.UUID { return f.manager }, 409, "PROJECT_MANAGER ACTIVE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			target := tt.target(f)
			path := projectPath(f.private, strings.Replace(tt.suffix, "{}", target.String(), 1))
			before := f.membership(t, f.private, target)

			// People without the right get nowhere.
			for name, denied := range map[string]struct {
				user uuid.UUID
				want int
			}{
				"member":   {f.otherMember, http.StatusForbidden},
				"outsider": {f.outsider, http.StatusNotFound},
				"left":     {f.left, http.StatusNotFound},
			} {
				if tt.status == http.StatusBadRequest {
					break
				}
				if rec := f.do(denied.user, tt.method, path, tt.body); rec.Code != denied.want {
					t.Errorf("%s got %d, want %d", name, rec.Code, denied.want)
				}
			}
			if got := f.membership(t, f.private, target); got != before {
				t.Fatalf("a denied request changed %q to %q", before, got)
			}

			expectStatus(t, f.do(f.manager, tt.method, path, tt.body), tt.status)
			if got := f.membership(t, f.private, target); got != tt.want {
				t.Errorf("membership = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAdminMayTakeAwayTheLastManager(t *testing.T) {
	f := newFixture(t)
	expectStatus(t, f.do(f.niteAdmin, "DELETE", projectPath(f.private, "/members/"+f.manager.String()), ""), http.StatusNoContent)
	if got := f.membership(t, f.private, f.manager); got != "PROJECT_MANAGER REMOVED" {
		t.Errorf("membership = %q", got)
	}
}

// A manager whose account is deactivated does not count as the one who remains.
func TestDeactivatedManagerDoesNotCount(t *testing.T) {
	f := newFixture(t)
	dbtest.Exec(t, f.api.SqlDB, "UPDATE projects_members SET role = 'PROJECT_MANAGER' WHERE user_id = $1", f.member)
	dbtest.Exec(t, f.api.SqlDB, "UPDATE users SET deactivated_at = NOW() WHERE id = $1", f.member)
	expectStatus(t, f.do(f.manager, "POST", projectPath(f.private, "/leave"), ""), http.StatusConflict)

	dbtest.Exec(t, f.api.SqlDB, "UPDATE users SET deactivated_at = NULL WHERE id = $1", f.member)
	expectStatus(t, f.do(f.manager, "POST", projectPath(f.private, "/leave"), ""), http.StatusNoContent)
}

// Two managers leaving at the same moment must not leave the project without one.
func TestManagersLeavingTogether(t *testing.T) {
	f := newFixture(t)
	dbtest.Exec(t, f.api.SqlDB, "UPDATE projects_members SET role = 'PROJECT_MANAGER' WHERE user_id = $1", f.member)

	for range 10 {
		dbtest.Exec(t, f.api.SqlDB, "UPDATE projects_members SET status = 'ACTIVE' WHERE user_id IN ($1, $2)", f.manager, f.member)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, user := range []uuid.UUID{f.manager, f.member} {
			wg.Go(func() { codes[i] = f.do(user, "POST", projectPath(f.private, "/leave"), "").Code })
		}
		wg.Wait()
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Fatalf("codes = %v, want one 204 and one 409", codes)
		}
	}
}

// Someone with the link of a private project can ask to join it, but learns its
// name only after an invitation.
func TestGetMembership(t *testing.T) {
	f := newFixture(t)

	for name, tt := range map[string]struct {
		user    uuid.UUID
		project database.Project
		want    membershipRes
	}{
		"outsider, private": {f.outsider, f.private, membershipRes{"", "PRIVATE", ""}},
		"pending, private":  {f.pending, f.private, membershipRes{"", "PRIVATE", "PENDING"}},
		"removed, private":  {f.removed, f.private, membershipRes{"", "PRIVATE", "REMOVED"}},
		"invited, private":  {f.invited, f.private, membershipRes{"private", "PRIVATE", "INVITED"}},
		"member, private":   {f.member, f.private, membershipRes{"private", "PRIVATE", "ACTIVE"}},
		"outsider, public":  {f.outsider, f.public, membershipRes{"public", "PUBLIC", ""}},
	} {
		rec := f.do(tt.user, "GET", projectPath(tt.project, "/membership"), "")
		if got := decodeBody[membershipRes](t, rec); got != tt.want {
			t.Errorf("%s = %+v, want %+v", name, got, tt.want)
		}
	}
	missing := database.Project{ID: uuid.New()}
	expectStatus(t, f.do(f.outsider, "GET", projectPath(missing, "/membership"), ""), http.StatusNotFound)
	expectStatus(t, f.do(f.outsider, "POST", projectPath(missing, "/join"), ""), http.StatusNotFound)
}

func TestMyInvitations(t *testing.T) {
	f := newFixture(t)
	for user, want := range map[uuid.UUID]int{f.invited: 2, f.pending: 0, f.member: 0} {
		rec := f.do(user, "GET", "/myinvitations", "")
		if got := decodeBody[[]database.ListMyProjectInvitationsRow](t, rec); len(got) != want {
			t.Errorf("%d invitations, want %d", len(got), want)
		}
	}
}
