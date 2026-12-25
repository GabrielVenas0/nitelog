package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestService(t *testing.T, handler http.HandlerFunc) *Service {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return &Service{client: &Client{
		token:      "token-de-teste",
		owner:      "conta",
		baseURL:    server.URL,
		httpClient: server.Client(),
	}}
}

func TestGitHubTaskSyncPostsToGivenRepository(t *testing.T) {
	var path, auth string
	var issue IssueRequest
	service := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&issue); err != nil {
			t.Errorf("payload inválido: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"html_url":"https://github.example/issues/7","number":7}`))
	})

	issueURL, err := service.GitHubTaskSync(context.Background(), "repo-a", "Corrigir login", "detalhes da tarefa")
	if err != nil {
		t.Fatal(err)
	}

	if path != "POST /repos/conta/repo-a/issues" {
		t.Errorf("requisição enviada para %q", path)
	}
	if auth != "Bearer token-de-teste" {
		t.Errorf("Authorization = %q", auth)
	}
	if issue.Title != "Corrigir login" || !strings.HasPrefix(issue.Body, "detalhes da tarefa\n") {
		t.Errorf("issue = %+v", issue)
	}
	if issueURL != "https://github.example/issues/7" {
		t.Errorf("issueURL = %q", issueURL)
	}
}

func TestGitHubTaskSyncReturnsErrorWhenGitHubRefuses(t *testing.T) {
	service := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	if _, err := service.GitHubTaskSync(context.Background(), "nao-existe", "Tarefa", ""); err == nil {
		t.Fatal("esperava um erro")
	}
}

func TestGitHubTaskSyncWithoutCredentialsSendsNothing(t *testing.T) {
	service := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("nenhuma requisição deveria ser enviada")
	})
	service.client.token = ""

	if _, err := service.GitHubTaskSync(context.Background(), "repo-a", "Tarefa", ""); err == nil {
		t.Fatal("esperava um erro")
	}
}
