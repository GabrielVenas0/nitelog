package handler

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
