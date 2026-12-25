package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// newTestAPI returns an API on an empty copy of the schema. It needs a
// PostgreSQL URL in TEST_DATABASE_URL, such as
// postgres://user:pass@localhost:5432/db?sslmode=disable. Each test gets its
// own PostgreSQL schema, so existing tables are not touched.
func newTestAPI(t *testing.T) *ApiConfig {
	t.Helper()

	rawURL := os.Getenv("TEST_DATABASE_URL")
	if rawURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	admin, err := sql.Open("postgres", rawURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})

	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	files, err := filepath.Glob("../../sql/schema/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("schema files not found: %v", err)
	}
	sort.Strings(files)
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}

	return &ApiConfig{DB: database.New(db), SqlDB: db}
}

type fixture struct {
	api *ApiConfig

	globalAdmin, projectAdmin, member, otherMember uuid.UUID
	unknownRole, outsider, deleted                 uuid.UUID

	project, otherProject database.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{api: newTestAPI(t), deleted: uuid.New()}

	f.globalAdmin = f.addUser(t, "global-admin", globalRoleAdmin)
	f.projectAdmin = f.addUser(t, "project-admin", globalRoleMember)
	f.member = f.addUser(t, "member", globalRoleMember)
	f.otherMember = f.addUser(t, "other-member", globalRoleMember)
	f.unknownRole = f.addUser(t, "unknown-role", globalRoleMember)
	f.outsider = f.addUser(t, "outsider", globalRoleMember)

	f.project = f.addProject(t, "project")
	f.otherProject = f.addProject(t, "other project")

	f.addMember(t, f.project, f.projectAdmin, projectRoleAdmin)
	f.addMember(t, f.project, f.member, projectRoleMember)
	f.addMember(t, f.project, f.otherMember, projectRoleMember)
	f.addMember(t, f.project, f.unknownRole, "something-else")
	// The outsider is an admin, but only of the other project.
	f.addMember(t, f.otherProject, f.outsider, projectRoleAdmin)

	return f
}

func (f *fixture) addUser(t *testing.T, name, role string) uuid.UUID {
	t.Helper()
	user, err := f.api.DB.CreateUser(context.Background(), database.CreateUserParams{
		Username: name, Email: name + "@example.com", PasswordHash: "!", Role: role,
	})
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func (f *fixture) addProject(t *testing.T, name string) database.Project {
	t.Helper()
	project, err := f.api.DB.CreateProject(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func (f *fixture) addMember(t *testing.T, project database.Project, user uuid.UUID, role string) {
	t.Helper()
	err := f.api.DB.AddProjectMember(context.Background(), database.AddProjectMemberParams{
		ProjectID: project.ID, UserID: user, Role: role,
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
	f.addTask(t, f.project, uuid.NullUUID{UUID: f.member, Valid: true})

	tests := []struct {
		name string
		user uuid.UUID
		want int
	}{
		{"global admin", f.globalAdmin, http.StatusOK},
		{"project admin", f.projectAdmin, http.StatusOK},
		{"member", f.member, http.StatusOK},
		{"unknown project role", f.unknownRole, http.StatusNotFound},
		{"admin of another project", f.outsider, http.StatusNotFound},
		{"deleted user", f.deleted, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := "/projects/" + f.project.ID.String()
			expectStatus(t, f.do(tt.user, "GET", path, ""), tt.want)
			expectStatus(t, f.do(tt.user, "GET", path+"/tasks", ""), tt.want)
		})
	}
}

func TestInaccessibleProjectLooksMissing(t *testing.T) {
	f := newFixture(t)

	for _, suffix := range []string{"", "/tasks"} {
		hidden := f.do(f.outsider, "GET", "/projects/"+f.project.ID.String()+suffix, "")
		missing := f.do(f.outsider, "GET", "/projects/"+uuid.NewString()+suffix, "")
		expectStatus(t, missing, http.StatusNotFound)
		if hidden.Code != missing.Code || hidden.Body.String() != missing.Body.String() {
			t.Errorf("hidden project answers %d %s, missing one %d %s", hidden.Code, hidden.Body, missing.Code, missing.Body)
		}
	}

	expectStatus(t, f.do(f.globalAdmin, "GET", "/projects/"+uuid.NewString(), ""), http.StatusNotFound)
	expectStatus(t, f.do(f.member, "GET", "/projects/not-a-uuid", ""), http.StatusBadRequest)
}

func TestCreateTaskAccess(t *testing.T) {
	f := newFixture(t)
	calls := blockGitHub(t)

	tests := []struct {
		name string
		user uuid.UUID
		want int
	}{
		{"global admin", f.globalAdmin, http.StatusCreated},
		{"project admin", f.projectAdmin, http.StatusCreated},
		{"member", f.member, http.StatusCreated},
		{"unknown project role", f.unknownRole, http.StatusNotFound},
		{"admin of another project", f.outsider, http.StatusNotFound},
		{"deleted user", f.deleted, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasksBefore, callsBefore := f.taskCount(t, f.project), *calls

			rec := f.do(tt.user, "POST", "/projects/"+f.project.ID.String()+"/tasks", `{"name":"new task"}`)
			expectStatus(t, rec, tt.want)

			created := f.taskCount(t, f.project) - tasksBefore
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
	byMember := uuid.NullUUID{UUID: f.member, Valid: true}

	tests := []struct {
		name    string
		user    uuid.UUID
		creator uuid.NullUUID
		want    int
	}{
		{"global admin", f.globalAdmin, byMember, http.StatusNoContent},
		{"project admin", f.projectAdmin, byMember, http.StatusNoContent},
		{"creator", f.member, byMember, http.StatusNoContent},
		{"member who is not the creator", f.otherMember, byMember, http.StatusForbidden},
		{"member, task without creator", f.member, uuid.NullUUID{}, http.StatusForbidden},
		{"creator who is no longer a member", f.outsider, uuid.NullUUID{UUID: f.outsider, Valid: true}, http.StatusNotFound},
		{"admin of another project", f.outsider, byMember, http.StatusNotFound},
		{"deleted user", f.deleted, byMember, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := f.addTask(t, f.project, tt.creator)
			before := f.taskCount(t, f.project)

			rec := f.do(tt.user, "DELETE", "/projects/"+f.project.ID.String()+"/tasks/"+task.ID.String(), "")
			expectStatus(t, rec, tt.want)

			wantLeft := before
			if tt.want == http.StatusNoContent {
				wantLeft--
			}
			if left := f.taskCount(t, f.project); left != wantLeft {
				t.Errorf("%d tasks left, want %d", left, wantLeft)
			}
		})
	}
}

// A user must not reach a task by naming a project where they have rights.
func TestDeleteTaskThroughAnotherProject(t *testing.T) {
	f := newFixture(t)
	task := f.addTask(t, f.project, uuid.NullUUID{UUID: f.member, Valid: true})

	rec := f.do(f.outsider, "DELETE", "/projects/"+f.otherProject.ID.String()+"/tasks/"+task.ID.String(), "")
	expectStatus(t, rec, http.StatusNotFound)
	if left := f.taskCount(t, f.project); left != 1 {
		t.Errorf("%d tasks left, want 1", left)
	}
}

func TestExploreHidesPrivateProjects(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name string
		user uuid.UUID
		want int
	}{
		{"member", f.member, 0},
		{"global admin", f.globalAdmin, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := f.do(tt.user, "GET", "/explore", "")
			expectStatus(t, rec, http.StatusOK)

			var projects []database.GetExploreProjectsRow
			if err := json.Unmarshal(rec.Body.Bytes(), &projects); err != nil {
				t.Fatal(err)
			}
			if len(projects) != tt.want {
				t.Errorf("listed %d projects, want %d", len(projects), tt.want)
			}
		})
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
	t.Setenv("JWT_SECRET", "test")
	api := newTestAPI(t)

	setAdminEnv(t, "boss", "boss@example.com", "long-enough")
	api.SeedAdmin()

	user, err := api.DB.GetUserByUsername(context.Background(), "boss")
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != globalRoleAdmin {
		t.Errorf("role = %q, want %q", user.Role, globalRoleAdmin)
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
	t.Setenv("JWT_SECRET", "test")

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
			_, err = api.DB.CreateUser(context.Background(), database.CreateUserParams{
				Username: "admin", Email: "admin@admin.com", PasswordHash: string(hash), Role: globalRoleAdmin,
			})
			if err != nil {
				t.Fatal(err)
			}
			if code := login(api, "admin", tt.password); code != http.StatusOK {
				t.Fatalf("login before = %d, want 200", code)
			}

			api.SeedAdmin()

			if code := login(api, "admin", tt.password); code != tt.want {
				t.Errorf("login after = %d, want %d", code, tt.want)
			}
		})
	}
}
