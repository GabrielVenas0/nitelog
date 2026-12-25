package handler

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"backend/internal/session"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// newTestAPI returns an API on an empty, migrated schema.
func newTestAPI(t *testing.T) *ApiConfig {
	t.Helper()
	db := dbtest.New(t)
	queries := database.New(db)
	return &ApiConfig{DB: queries, SqlDB: db, Sessions: session.NewStore(queries)}
}

type fixture struct {
	api *ApiConfig

	// People, named after what they are in the private and public projects.
	niteAdmin, manager, member, otherMember, projectGuest uuid.UUID
	invited, pending, left, removed                       uuid.UUID
	outsider                                              uuid.UUID
	// Global GUESTs: one is an ACTIVE manager of both projects, one is in none.
	guestManager, guest uuid.UUID
	// Someone who is not in the database.
	unknown uuid.UUID

	private, public database.Project
	// The outsider manages this one.
	other database.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{api: newTestAPI(t), unknown: uuid.New()}

	f.private = f.addProject(t, "private", "PRIVATE")
	f.public = f.addProject(t, "public", "PUBLIC")
	f.other = f.addProject(t, "other", "PRIVATE")

	f.niteAdmin = f.addUser(t, "nite-admin", "NITE_ADMIN")
	f.guest = f.addUser(t, "guest", "GUEST")
	f.outsider = f.addUser(t, "outsider", "MEMBER")
	f.addMember(t, f.other, f.outsider, "PROJECT_MANAGER", "ACTIVE")

	for _, m := range []struct {
		user                           *uuid.UUID
		name, globalRole, role, status string
	}{
		{&f.manager, "manager", "MEMBER", "PROJECT_MANAGER", "ACTIVE"},
		{&f.member, "member", "MEMBER", "MEMBER", "ACTIVE"},
		{&f.otherMember, "other-member", "MEMBER", "MEMBER", "ACTIVE"},
		{&f.projectGuest, "project-guest", "MEMBER", "GUEST", "ACTIVE"},
		{&f.invited, "invited", "MEMBER", "PROJECT_MANAGER", "INVITED"},
		{&f.pending, "pending", "MEMBER", "PROJECT_MANAGER", "PENDING"},
		{&f.left, "left", "MEMBER", "PROJECT_MANAGER", "LEFT"},
		{&f.removed, "removed", "MEMBER", "PROJECT_MANAGER", "REMOVED"},
		{&f.guestManager, "guest-manager", "GUEST", "PROJECT_MANAGER", "ACTIVE"},
	} {
		*m.user = f.addUser(t, m.name, m.globalRole)
		f.addMember(t, f.private, *m.user, m.role, m.status)
		f.addMember(t, f.public, *m.user, m.role, m.status)
	}

	return f
}

func (f *fixture) addUser(t *testing.T, name, globalRole string) uuid.UUID {
	t.Helper()
	user, err := f.api.DB.CreateUser(context.Background(), database.CreateUserParams{
		Username: name, Email: name + "@example.com", PasswordHash: "!", GlobalRole: globalRole,
	})
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func (f *fixture) addProject(t *testing.T, name, visibility string) database.Project {
	t.Helper()
	project, err := f.api.DB.CreateProject(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, f.api.SqlDB, "UPDATE projects SET visibility = $1 WHERE id = $2", visibility, project.ID)
	return project
}

func (f *fixture) addMember(t *testing.T, project database.Project, user uuid.UUID, role, status string) {
	t.Helper()
	err := f.api.DB.AddProjectMember(context.Background(), database.AddProjectMemberParams{
		ProjectID: project.ID, UserID: user, Role: role, Status: status,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) addTask(t *testing.T, project database.Project, creator uuid.NullUUID) database.Task {
	t.Helper()
	task, err := f.api.DB.CreateTask(context.Background(), database.CreateTaskParams{
		Name: "task", ProjectID: project.ID, CreatorID: creator,
	})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func (f *fixture) taskCount(t *testing.T, project database.Project) int {
	t.Helper()
	tasks, err := f.api.DB.ListProjectTasks(context.Background(), project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return len(tasks)
}

// do sends a request as userID, in the form AuthMiddleware hands it on.
func (f *fixture) do(userID uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /projects", f.api.CreateProject)
	mux.HandleFunc("GET /myprojects", f.api.GetMyProjects)
	mux.HandleFunc("GET /explore", f.api.GetExploreProjects)
	mux.HandleFunc("GET /projects/{id}", f.api.GetProjectByID)
	mux.HandleFunc("GET /projects/{project_id}/tasks", f.api.ListProjectTasks)
	mux.HandleFunc("POST /projects/{project_id}/tasks", f.api.CreateTask)
	mux.HandleFunc("DELETE /projects/{project_id}/tasks/{task_id}", f.api.DeleteTask)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID.String()))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Errorf("status = %d, want %d (body: %s)", rec.Code, want, rec.Body)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// blockGitHub keeps CreateTask from reaching GitHub and counts its attempts.
func blockGitHub(t *testing.T) *int {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "test")
	t.Setenv("GITHUB_OWNER", "test")

	calls := 0
	original := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("network disabled in tests")
	})
	t.Cleanup(func() { http.DefaultTransport = original })
	return &calls
}

func TestReadAccess(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name        string
		user        uuid.UUID
		wantPrivate int
		wantPublic  int
	}{
		{"nite admin", f.niteAdmin, http.StatusOK, http.StatusOK},
		{"manager", f.manager, http.StatusOK, http.StatusOK},
		{"member", f.member, http.StatusOK, http.StatusOK},
		{"project guest", f.projectGuest, http.StatusOK, http.StatusOK},
		{"invited", f.invited, http.StatusNotFound, http.StatusOK},
		{"pending", f.pending, http.StatusNotFound, http.StatusOK},
		{"left", f.left, http.StatusNotFound, http.StatusOK},
		{"removed", f.removed, http.StatusNotFound, http.StatusOK},
		{"manager of another project", f.outsider, http.StatusNotFound, http.StatusOK},
		{"global guest", f.guest, http.StatusNotFound, http.StatusOK},
		{"global guest with a membership", f.guestManager, http.StatusNotFound, http.StatusOK},
		{"unknown user", f.unknown, http.StatusNotFound, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, suffix := range []string{"", "/tasks"} {
				expectStatus(t, f.do(tt.user, "GET", "/projects/"+f.private.ID.String()+suffix, ""), tt.wantPrivate)
				expectStatus(t, f.do(tt.user, "GET", "/projects/"+f.public.ID.String()+suffix, ""), tt.wantPublic)
			}
		})
	}
}

func TestInaccessibleProjectLooksMissing(t *testing.T) {
	f := newFixture(t)

	for _, suffix := range []string{"", "/tasks"} {
		hidden := f.do(f.outsider, "GET", "/projects/"+f.private.ID.String()+suffix, "")
		missing := f.do(f.outsider, "GET", "/projects/"+uuid.NewString()+suffix, "")
		expectStatus(t, missing, http.StatusNotFound)
		if hidden.Code != missing.Code || hidden.Body.String() != missing.Body.String() {
			t.Errorf("hidden project answers %d %s, missing one %d %s", hidden.Code, hidden.Body, missing.Code, missing.Body)
		}
	}

	expectStatus(t, f.do(f.niteAdmin, "GET", "/projects/"+uuid.NewString(), ""), http.StatusNotFound)
	expectStatus(t, f.do(f.member, "GET", "/projects/not-a-uuid", ""), http.StatusBadRequest)
}

func TestProjectLists(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name        string
		user        uuid.UUID
		wantMine    []string
		wantExplore []string
	}{
		{"nite admin", f.niteAdmin, nil, []string{"other", "private", "public"}},
		{"member", f.member, []string{"private", "public"}, nil},
		{"invited", f.invited, nil, []string{"public"}},
		{"left", f.left, nil, []string{"public"}},
		{"removed", f.removed, nil, []string{"public"}},
		{"outsider", f.outsider, []string{"other"}, []string{"public"}},
		{"global guest", f.guest, nil, []string{"public"}},
		{"global guest with a membership", f.guestManager, []string{"public"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for path, want := range map[string][]string{"/myprojects": tt.wantMine, "/explore": tt.wantExplore} {
				rec := f.do(tt.user, "GET", path, "")
				expectStatus(t, rec, http.StatusOK)

				var projects []struct{ Name string }
				if err := json.Unmarshal(rec.Body.Bytes(), &projects); err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, p := range projects {
					names = append(names, p.Name)
				}
				slices.Sort(names)
				if !slices.Equal(names, want) {
					t.Errorf("%s = %v, want %v", path, names, want)
				}
			}
		})
	}
}

func TestCreateProjectAccess(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name string
		user uuid.UUID
		want int
	}{
		{"nite admin", f.niteAdmin, http.StatusCreated},
		{"member", f.outsider, http.StatusCreated},
		{"guest", f.guest, http.StatusForbidden},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := fmt.Sprintf("new project %d", i)
			expectStatus(t, f.do(tt.user, "POST", "/projects", `{"name":"`+name+`"}`), tt.want)

			var created bool
			err := f.api.SqlDB.QueryRow("SELECT EXISTS (SELECT 1 FROM projects WHERE name = $1)", name).Scan(&created)
			if err != nil {
				t.Fatal(err)
			}
			if created != (tt.want == http.StatusCreated) {
				t.Errorf("created = %v", created)
			}
		})
	}
}

// The person who creates a project can use it right away.
func TestCreatorCanUseNewProject(t *testing.T) {
	f := newFixture(t)
	expectStatus(t, f.do(f.outsider, "POST", "/projects", `{"name":"brand new"}`), http.StatusCreated)

	var id string
	if err := f.api.SqlDB.QueryRow("SELECT id FROM projects WHERE name = 'brand new'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, f.do(f.outsider, "GET", "/projects/"+id, ""), http.StatusOK)
}

func TestCreateTaskAccess(t *testing.T) {
	f := newFixture(t)
	calls := blockGitHub(t)

	tests := []struct {
		name    string
		user    uuid.UUID
		project database.Project
		want    int
	}{
		{"nite admin", f.niteAdmin, f.private, http.StatusCreated},
		{"manager", f.manager, f.private, http.StatusCreated},
		{"member", f.member, f.private, http.StatusCreated},
		{"project guest", f.projectGuest, f.private, http.StatusForbidden},
		{"left", f.left, f.private, http.StatusNotFound},
		{"manager of another project", f.outsider, f.private, http.StatusNotFound},
		{"global guest with a membership", f.guestManager, f.private, http.StatusNotFound},
		{"unknown user", f.unknown, f.private, http.StatusNotFound},
		{"public, member", f.member, f.public, http.StatusCreated},
		{"public, not a member", f.outsider, f.public, http.StatusForbidden},
		{"public, left", f.left, f.public, http.StatusForbidden},
		{"public, invited", f.invited, f.public, http.StatusForbidden},
		{"public, global guest", f.guest, f.public, http.StatusForbidden},
		{"public, global guest with a membership", f.guestManager, f.public, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasksBefore, callsBefore := f.taskCount(t, tt.project), *calls

			rec := f.do(tt.user, "POST", "/projects/"+tt.project.ID.String()+"/tasks", `{"name":"new task"}`)
			expectStatus(t, rec, tt.want)

			created := f.taskCount(t, tt.project) - tasksBefore
			if tt.want == http.StatusCreated {
				if created != 1 {
					t.Errorf("created %d tasks, want 1", created)
				}
				return
			}
			if created != 0 || *calls != callsBefore {
				t.Errorf("denied request created %d tasks and made %d GitHub calls", created, *calls-callsBefore)
			}
		})
	}
}

func TestDeleteTaskAccess(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name    string
		user    uuid.UUID
		creator uuid.UUID
		project database.Project
		want    int
	}{
		{"nite admin", f.niteAdmin, f.member, f.private, http.StatusNoContent},
		{"manager", f.manager, f.member, f.private, http.StatusNoContent},
		{"creator", f.member, f.member, f.private, http.StatusNoContent},
		{"member who is not the creator", f.otherMember, f.member, f.private, http.StatusForbidden},
		{"creator who is now a project guest", f.projectGuest, f.projectGuest, f.private, http.StatusForbidden},
		{"creator who left", f.left, f.left, f.private, http.StatusNotFound},
		{"manager of another project", f.outsider, f.member, f.private, http.StatusNotFound},
		{"unknown user", f.unknown, f.member, f.private, http.StatusNotFound},
		{"public, creator who left", f.left, f.left, f.public, http.StatusForbidden},
		{"public, not a member", f.outsider, f.member, f.public, http.StatusForbidden},
		{"public, global guest with a membership", f.guestManager, f.guestManager, f.public, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := f.addTask(t, tt.project, uuid.NullUUID{UUID: tt.creator, Valid: true})
			before := f.taskCount(t, tt.project)

			rec := f.do(tt.user, "DELETE", "/projects/"+tt.project.ID.String()+"/tasks/"+task.ID.String(), "")
			expectStatus(t, rec, tt.want)

			wantLeft := before
			if tt.want == http.StatusNoContent {
				wantLeft--
			}
			if left := f.taskCount(t, tt.project); left != wantLeft {
				t.Errorf("%d tasks left, want %d", left, wantLeft)
			}
		})
	}

	t.Run("member, task without creator", func(t *testing.T) {
		task := f.addTask(t, f.private, uuid.NullUUID{})
		rec := f.do(f.member, "DELETE", "/projects/"+f.private.ID.String()+"/tasks/"+task.ID.String(), "")
		expectStatus(t, rec, http.StatusForbidden)
	})
}

// A user must not reach a task by naming a project where they have rights.
func TestDeleteTaskThroughAnotherProject(t *testing.T) {
	f := newFixture(t)
	task := f.addTask(t, f.private, uuid.NullUUID{UUID: f.member, Valid: true})

	rec := f.do(f.outsider, "DELETE", "/projects/"+f.other.ID.String()+"/tasks/"+task.ID.String(), "")
	expectStatus(t, rec, http.StatusNotFound)
	if left := f.taskCount(t, f.private); left != 1 {
		t.Errorf("%d tasks left, want 1", left)
	}
}

func setAdminEnv(t *testing.T, username, email, password string) {
	t.Helper()
	t.Setenv("ADMIN_USERNAME", username)
	t.Setenv("ADMIN_EMAIL", email)
	t.Setenv("ADMIN_PASSWORD", password)
}

func login(api *ApiConfig, username, password string) int {
	body, _ := json.Marshal(userReq{Username: username, Password: password})
	rec := httptest.NewRecorder()
	api.Login(rec, httptest.NewRequest("POST", "/auth/login", strings.NewReader(string(body))))
	return rec.Code
}

func countUsers(t *testing.T, api *ApiConfig) int {
	t.Helper()
	var n int
	if err := api.SqlDB.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSeedAdminNeedsConfiguration(t *testing.T) {
	tests := []struct{ name, username, email, password string }{
		{"nothing set", "", "", ""},
		{"password missing", "boss", "boss@example.com", ""},
		{"password too short", "boss", "boss@example.com", "1234567"},
		{"email missing", "boss", "", "long-enough"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newTestAPI(t)
			setAdminEnv(t, tt.username, tt.email, tt.password)
			api.SeedAdmin()
			if n := countUsers(t, api); n != 0 {
				t.Errorf("created %d users, want 0", n)
			}
		})
	}
}

func TestSeedAdminFromConfiguration(t *testing.T) {
	api := newTestAPI(t)

	setAdminEnv(t, "boss", "boss@example.com", "long-enough")
	api.SeedAdmin()

	user, err := api.DB.GetUserByUsername(context.Background(), "boss")
	if err != nil {
		t.Fatal(err)
	}
	if user.GlobalRole != rbac.GlobalRoleNiteAdmin {
		t.Errorf("role = %q, want %q", user.GlobalRole, rbac.GlobalRoleNiteAdmin)
	}

	// A restart with another password must not reset the account.
	setAdminEnv(t, "boss", "boss@example.com", "another-password")
	api.SeedAdmin()
	if code := login(api, "boss", "long-enough"); code != http.StatusOK {
		t.Errorf("login with the original password = %d, want 200", code)
	}
	if code := login(api, "boss", "another-password"); code != http.StatusUnauthorized {
		t.Errorf("login with the new password = %d, want 401", code)
	}
}

func TestSeedAdminLocksOldDefaultLogin(t *testing.T) {
	tests := []struct {
		name, password string
		want           int
	}{
		{"default password", "admin", http.StatusUnauthorized},
		{"password was changed", "changed-password", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newTestAPI(t)
			setAdminEnv(t, "", "", "")

			hash, err := bcrypt.GenerateFromPassword([]byte(tt.password), bcrypt.MinCost)
			if err != nil {
				t.Fatal(err)
			}
			user, err := api.DB.CreateUser(context.Background(), database.CreateUserParams{
				Username: "admin", Email: "admin@admin.com", PasswordHash: string(hash), GlobalRole: rbac.GlobalRoleNiteAdmin,
			})
			if err != nil {
				t.Fatal(err)
			}
			if code := login(api, "admin", tt.password); code != http.StatusOK {
				t.Fatalf("login before = %d, want 200", code)
			}
			token, err := api.Sessions.Create(context.Background(), user.ID)
			if err != nil {
				t.Fatal(err)
			}

			api.SeedAdmin()

			if code := login(api, "admin", tt.password); code != tt.want {
				t.Errorf("login after = %d, want %d", code, tt.want)
			}

			// A session opened before the lock must end with it.
			_, err = api.Sessions.Use(context.Background(), token)
			if ended := errors.Is(err, session.ErrInvalid); ended != (tt.want == http.StatusUnauthorized) {
				t.Errorf("earlier session ended = %v (%v)", ended, err)
			}
		})
	}
}
