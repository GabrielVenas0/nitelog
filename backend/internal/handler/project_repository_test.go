package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
)

type issueCall struct {
	repo, title, description string
}

type fakeIssues struct {
	calls []issueCall
	err   error
}

func (f *fakeIssues) GitHubTaskSync(_ context.Context, repo, title, description string) (string, error) {
	f.calls = append(f.calls, issueCall{repo, title, description})
	return "https://github.example/issues/1", f.err
}

func newTestAPI(t *testing.T) (*ApiConfig, sqlmock.Sqlmock, *fakeIssues) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})

	issues := &fakeIssues{}
	return &ApiConfig{DB: database.New(db), SqlDB: db, Issues: issues}, mock, issues
}

func newRequest(method, body string, userID uuid.UUID) *http.Request {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	return r.WithContext(context.WithValue(r.Context(), middleware.UserIDKey, userID.String()))
}

func projectRow(id uuid.UUID, name string, repo any) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"id", "name", "created_at", "updated_at", "github_repo"}).
		AddRow(id.String(), name, now, now, repo)
}

func createTask(t *testing.T, api *ApiConfig, mock sqlmock.Sqlmock, projectName string, repo, label any) *httptest.ResponseRecorder {
	t.Helper()
	userID, projectID := uuid.New(), uuid.New()
	now := time.Now()

	mock.ExpectQuery("INSERT INTO tasks").
		WithArgs("Corrigir login", projectID, uuid.NullUUID{UUID: userID, Valid: true}).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "project_id", "creator_id", "status", "label", "created_at", "updated_at"}).
			AddRow(uuid.NewString(), "Corrigir login", projectID.String(), userID.String(), "Não iniciado", label, now, now))
	mock.ExpectQuery("FROM projects").WithArgs(projectID).WillReturnRows(projectRow(projectID, projectName, repo))

	r := newRequest(http.MethodPost, `{"name":"Corrigir login"}`, userID)
	r.SetPathValue("project_id", projectID.String())
	w := httptest.NewRecorder()
	api.CreateTask(w, r)
	return w
}

func TestCreateTaskSendsIssueToTheProjectRepository(t *testing.T) {
	api, mock, issues := newTestAPI(t)

	for _, w := range []*httptest.ResponseRecorder{
		createTask(t, api, mock, "Projeto A", "repo-a", "bug"),
		createTask(t, api, mock, "Projeto B", "repo-b", nil),
	} {
		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}
	}

	want := []issueCall{
		{"repo-a", "Corrigir login", "**Tarefa:** Corrigir login\n**Projeto:** Projeto A\n**Status:** Não iniciado\n**Etiqueta:** bug"},
		{"repo-b", "Corrigir login", "**Tarefa:** Corrigir login\n**Projeto:** Projeto B\n**Status:** Não iniciado"},
	}
	if len(issues.calls) != len(want) {
		t.Fatalf("issues = %+v", issues.calls)
	}
	for i := range want {
		if issues.calls[i] != want[i] {
			t.Errorf("issue %d = %+v, esperava %+v", i, issues.calls[i], want[i])
		}
	}
}

func TestCreateTaskWithoutRepositoryCreatesNoIssue(t *testing.T) {
	api, mock, issues := newTestAPI(t)

	w := createTask(t, api, mock, "Projeto A", nil, nil)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if len(issues.calls) != 0 {
		t.Errorf("nenhuma issue deveria ser criada: %+v", issues.calls)
	}
}

func TestCreateTaskSucceedsWhenGitHubFails(t *testing.T) {
	api, mock, issues := newTestAPI(t)
	issues.err = errors.New("GitHub fora do ar")

	w := createTask(t, api, mock, "Projeto A", "repo-a", nil)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if len(issues.calls) != 1 {
		t.Errorf("issues = %+v", issues.calls)
	}
}

func TestCreateProjectStoresRepository(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		repo any
	}{
		"com repositório": {`{"name":"Projeto A","github_repo":" repo-a "}`, "repo-a"},
		"sem repositório": {`{"name":"Projeto A"}`, nil},
		"em branco":       {`{"name":"Projeto A","github_repo":""}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			api, mock, _ := newTestAPI(t)
			projectID, userID := uuid.New(), uuid.New()

			mock.ExpectBegin()
			mock.ExpectQuery("INSERT INTO projects").WithArgs("Projeto A", tc.repo).
				WillReturnRows(projectRow(projectID, "Projeto A", tc.repo))
			mock.ExpectExec("INSERT INTO projects_members").WithArgs(projectID, userID, "admin").
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			w := httptest.NewRecorder()
			api.CreateProject(w, newRequest(http.MethodPost, tc.body, userID))

			if w.Code != http.StatusCreated {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}
		})
	}
}

func TestCreateProjectRejectsInvalidRepository(t *testing.T) {
	api, mock, _ := newTestAPI(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	w := httptest.NewRecorder()
	api.CreateProject(w, newRequest(http.MethodPost, `{"name":"Projeto A","github_repo":"conta/repo-a"}`, uuid.New()))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
}

func TestNormalizeGithubRepoRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{"conta/repo", "https://github.com/conta/repo", "..", ".", "um repo", "repo?x=1", strings.Repeat("a", 101)} {
		if _, err := normalizeGithubRepo(&name); err == nil {
			t.Errorf("%q deveria ser recusado", name)
		}
	}
}

func TestUpdateProjectRepository(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		repo any
	}{
		"define":           {`{"github_repo":"repo-b"}`, "repo-b"},
		"remove com null":  {`{"github_repo":null}`, nil},
		"remove com vazio": {`{"github_repo":""}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			api, mock, _ := newTestAPI(t)
			projectID, userID := uuid.New(), uuid.New()
			mock.ExpectQuery("UPDATE projects").WithArgs(tc.repo, projectID, userID).
				WillReturnRows(projectRow(projectID, "Projeto A", tc.repo))

			r := newRequest(http.MethodPut, tc.body, userID)
			r.SetPathValue("id", projectID.String())
			w := httptest.NewRecorder()
			api.UpdateProjectRepository(w, r)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}
			var res map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
			if res["github_repo"] != tc.repo {
				t.Errorf("github_repo = %v, esperava %v", res["github_repo"], tc.repo)
			}
		})
	}
}

func TestUpdateProjectRepositoryRefusesNonAdmin(t *testing.T) {
	api, mock, _ := newTestAPI(t)
	projectID, userID := uuid.New(), uuid.New()
	mock.ExpectQuery("UPDATE projects").WithArgs("repo-b", projectID, userID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "created_at", "updated_at", "github_repo"}))

	r := newRequest(http.MethodPut, `{"github_repo":"repo-b"}`, userID)
	r.SetPathValue("id", projectID.String())
	w := httptest.NewRecorder()
	api.UpdateProjectRepository(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
}
