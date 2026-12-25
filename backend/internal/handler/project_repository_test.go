package handler

import (
	"backend/internal/database"
	"backend/internal/dbtest"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

// newIssueAPI devolve uma API com banco próprio que registra as issues em vez de chamar o GitHub.
func newIssueAPI(t *testing.T) (*ApiConfig, *fakeIssues) {
	t.Helper()
	api := newTestAPI(t)
	issues := &fakeIssues{}
	api.Issues = issues
	return api, issues
}

func addIssueUser(t *testing.T, api *ApiConfig, name, globalRole string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	dbtest.Exec(t, api.SqlDB, `INSERT INTO users (id, username, email, password_hash, global_role) VALUES ($1, $2, $2, 'x', $3)`, id, name, globalRole)
	return id
}

func addIssueProject(t *testing.T, api *ApiConfig, name string, repo *string) database.Project {
	t.Helper()
	project, err := api.DB.CreateProject(context.Background(), database.CreateProjectParams{Name: name, GithubRepo: repo, Visibility: rbac.VisibilityPrivate})
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func addIssueMember(t *testing.T, api *ApiConfig, project database.Project, user uuid.UUID, role, status string) {
	t.Helper()
	dbtest.Exec(t, api.SqlDB, `INSERT INTO projects_members (project_id, user_id, role, status) VALUES ($1, $2, $3, $4)`, project.ID, user, role, status)
}

// callAs executa o handler como o usuário, com os parâmetros de rota do projeto.
func callAs(user uuid.UUID, handler http.HandlerFunc, project uuid.UUID, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserIDKey, user.String()))
	r.SetPathValue("id", project.String())
	r.SetPathValue("project_id", project.String())
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

func storedRepo(t *testing.T, api *ApiConfig, project uuid.UUID) string {
	t.Helper()
	row, err := api.DB.GetProjectById(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if row.GithubRepo == nil {
		return ""
	}
	return *row.GithubRepo
}

func repoName(name string) *string { return &name }

func TestCreateTaskSendsIssueToTheProjectRepository(t *testing.T) {
	api, issues := newIssueAPI(t)
	user := addIssueUser(t, api, "gerente", "MEMBER")

	for name, repo := range map[string]string{"Projeto A": "repo-a", "Projeto B": "repo-b"} {
		project := addIssueProject(t, api, name, repoName(repo))
		addIssueMember(t, api, project, user, rbac.ProjectRoleManager, rbac.MembershipActive)
		issues.calls = nil

		w := callAs(user, api.CreateTask, project.ID, `{"name":"Corrigir login"}`)
		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}

		const wantURL = "https://github.example/issues/1"
		var created database.Task
		if err := json.NewDecoder(w.Body).Decode(&created); err != nil {
			t.Fatal(err)
		}
		if created.IssueUrl == nil || *created.IssueUrl != wantURL {
			t.Errorf("issue_url na resposta = %v", created.IssueUrl)
		}
		tasks, err := api.DB.ListProjectTasks(context.Background(), project.ID)
		if err != nil || len(tasks) != 1 {
			t.Fatalf("tarefas = %v, %v", tasks, err)
		}
		if tasks[0].IssueUrl == nil || *tasks[0].IssueUrl != wantURL {
			t.Errorf("issue_url salvo = %v", tasks[0].IssueUrl)
		}

		want := issueCall{repo, "Corrigir login", "**Tarefa:** Corrigir login\n**Projeto:** " + name + "\n**Status:** Não iniciado"}
		if len(issues.calls) != 1 || issues.calls[0] != want {
			t.Errorf("issues = %+v, esperava %+v", issues.calls, want)
		}
	}
}

func TestIssueDescriptionIncludesLabel(t *testing.T) {
	task := database.Task{Name: "Corrigir login", Status: "Concluído"}
	task.Label.String, task.Label.Valid = "bug", true

	if got := issueDescription(database.Project{Name: "Projeto A"}, task); !strings.HasSuffix(got, "\n**Etiqueta:** bug") {
		t.Errorf("descrição = %q", got)
	}
}

func TestIssueDescriptionIncludesTaskDescription(t *testing.T) {
	task := database.Task{Name: "Corrigir login", Status: "Não iniciado", Description: "Falha no Safari."}

	if got := issueDescription(database.Project{Name: "Projeto A"}, task); !strings.HasSuffix(got, "**Status:** Não iniciado\n\nFalha no Safari.") {
		t.Errorf("descrição = %q", got)
	}
}

func TestCreateTaskWithoutIssue(t *testing.T) {
	for name, tc := range map[string]struct {
		repo      *string
		err       error
		wantCalls int
	}{
		"sem repositório": {nil, nil, 0},
		"falha do GitHub": {repoName("repo-a"), errors.New("GitHub fora do ar"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			api, issues := newIssueAPI(t)
			issues.err = tc.err
			user := addIssueUser(t, api, "gerente", "MEMBER")
			project := addIssueProject(t, api, "Projeto A", tc.repo)
			addIssueMember(t, api, project, user, rbac.ProjectRoleManager, rbac.MembershipActive)

			if w := callAs(user, api.CreateTask, project.ID, `{"name":"Corrigir login"}`); w.Code != http.StatusCreated {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}
			if len(issues.calls) != tc.wantCalls {
				t.Errorf("issues = %+v", issues.calls)
			}
			tasks, err := api.DB.ListProjectTasks(context.Background(), project.ID)
			if err != nil || len(tasks) != 1 {
				t.Fatalf("a tarefa deveria estar salva: %v, %v", tasks, err)
			}
			if tasks[0].IssueUrl != nil {
				t.Errorf("issue_url = %q, esperava nenhum", *tasks[0].IssueUrl)
			}
		})
	}
}

func TestCreateProjectStoresRepository(t *testing.T) {
	api, _ := newIssueAPI(t)
	user := addIssueUser(t, api, "criador", "MEMBER")

	for name, tc := range map[string]struct {
		field      string
		wantStatus int
		wantRepo   string
	}{
		"Com repo":  {`,"github_repo":" repo-a "`, http.StatusCreated, "repo-a"},
		"Sem repo":  {``, http.StatusCreated, ""},
		"Em branco": {`,"github_repo":""`, http.StatusCreated, ""},
		"Invalido":  {`,"github_repo":"conta/repo-a"`, http.StatusBadRequest, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := callAs(user, api.CreateProject, uuid.Nil, `{"name":"`+name+`"`+tc.field+`}`)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}

			projects, err := api.DB.GetMyProjects(context.Background(), user)
			if err != nil {
				t.Fatal(err)
			}
			created := false
			for _, p := range projects {
				if p.Name == name {
					created = true
					if got := storedRepo(t, api, p.ID); got != tc.wantRepo {
						t.Errorf("repositório = %q, esperava %q", got, tc.wantRepo)
					}
				}
			}
			if created != (tc.wantStatus == http.StatusCreated) {
				t.Errorf("projeto criado = %v", created)
			}
		})
	}
}

func TestNormalizeGithubRepoRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{"conta/repo", "https://github.com/conta/repo", "..", ".", "um repo", "repo?x=1", strings.Repeat("a", 101)} {
		if _, err := normalizeGithubRepo(&name); err == nil {
			t.Errorf("%q deveria ser recusado", name)
		}
	}
}

func TestUpdateProjectRepositoryAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		globalRole, projectRole, status string
		want                            int
	}{
		"gerente ativo":      {"MEMBER", "PROJECT_MANAGER", "ACTIVE", http.StatusOK},
		"admin sem vínculo":  {"NITE_ADMIN", "", "", http.StatusOK},
		"gerente que saiu":   {"MEMBER", "PROJECT_MANAGER", "LEFT", http.StatusNotFound},
		"gerente removido":   {"MEMBER", "PROJECT_MANAGER", "REMOVED", http.StatusNotFound},
		"gerente convidado":  {"MEMBER", "PROJECT_MANAGER", "INVITED", http.StatusNotFound},
		"membro ativo":       {"MEMBER", "MEMBER", "ACTIVE", http.StatusForbidden},
		"membro sem vínculo": {"MEMBER", "", "", http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			api, _ := newIssueAPI(t)
			user := addIssueUser(t, api, "usuario", tc.globalRole)
			project := addIssueProject(t, api, "Projeto A", repoName("repo-a"))
			other := addIssueProject(t, api, "Projeto B", repoName("outro"))
			if tc.projectRole != "" {
				addIssueMember(t, api, project, user, tc.projectRole, tc.status)
			}

			w := callAs(user, api.UpdateProjectRepository, project.ID, `{"github_repo":"repo-b"}`)
			if w.Code != tc.want {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}

			wantRepo := "repo-a"
			if tc.want == http.StatusOK {
				wantRepo = "repo-b"
			}
			if got := storedRepo(t, api, project.ID); got != wantRepo {
				t.Errorf("repositório = %q, esperava %q", got, wantRepo)
			}
			if got := storedRepo(t, api, other.ID); got != "outro" {
				t.Errorf("outro projeto foi alterado: %q", got)
			}
		})
	}
}

func TestUpdateProjectRepositoryClears(t *testing.T) {
	api, _ := newIssueAPI(t)
	user := addIssueUser(t, api, "gerente", "MEMBER")
	project := addIssueProject(t, api, "Projeto A", repoName("repo-a"))
	addIssueMember(t, api, project, user, rbac.ProjectRoleManager, rbac.MembershipActive)

	if w := callAs(user, api.UpdateProjectRepository, project.ID, `{"github_repo":null}`); w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if got := storedRepo(t, api, project.ID); got != "" {
		t.Errorf("repositório = %q, esperava nenhum", got)
	}
}
