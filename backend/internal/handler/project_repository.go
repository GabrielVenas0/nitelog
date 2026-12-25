package handler

import (
	"backend/internal/database"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
)

var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

var errInvalidGithubRepo = errors.New("repositório inválido: informe apenas o nome, sem a conta ou a URL (ex: nitelog)")

// normalizeGithubRepo devolve nil quando o projeto não tem repositório.
func normalizeGithubRepo(repo *string) (*string, error) {
	if repo == nil {
		return nil, nil
	}

	name := strings.TrimSpace(*repo)
	if name == "" {
		return nil, nil
	}

	if name == "." || name == ".." || !githubRepoPattern.MatchString(name) {
		return nil, errInvalidGithubRepo
	}

	return &name, nil
}

type projectRepositoryReq struct {
	GithubRepo *string `json:"github_repo"`
}

// UpdateProjectRepository define ou remove (null ou vazio) o repositório do projeto.
func (api *ApiConfig) UpdateProjectRepository(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	if !access.canUpdateSettings() {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para alterar este projeto.")
		return
	}

	var req projectRepositoryReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}

	githubRepo, err := normalizeGithubRepo(req.GithubRepo)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	project, err := api.DB.UpdateProjectGithubRepo(r.Context(), database.UpdateProjectGithubRepoParams{
		ID:         access.projectID,
		GithubRepo: githubRepo,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar o repositório do projeto.")
		return
	}

	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(project); err != nil {
		log.Printf("[UpdateProjectRepository] Erro ao encodar %v", err)
	}
}

// syncTaskIssue cria a issue da tarefa no repositório do projeto dela, salva o
// link na tarefa e o devolve. Devolve nil quando nenhuma issue foi criada.
// A tarefa já foi salva, então uma falha aqui é registrada e não desfaz a criação.
func (api *ApiConfig) syncTaskIssue(ctx context.Context, task database.Task) *string {
	// Se o cliente desconectar agora, a issue ainda precisa ser criada.
	ctx = context.WithoutCancel(ctx)

	project, err := api.DB.GetProjectById(ctx, task.ProjectID)
	if err != nil {
		log.Printf("[syncTaskIssue] Erro ao buscar o projeto da tarefa %s: %v", task.ID, err)
		return nil
	}

	if project.GithubRepo == nil || *project.GithubRepo == "" {
		return nil
	}

	issueURL, err := api.Issues.GitHubTaskSync(ctx, *project.GithubRepo, task.Name, issueDescription(project, task))
	if err != nil {
		log.Printf("[syncTaskIssue] Não foi possível criar a issue da tarefa %s: %v", task.ID, err)
		return nil
	}

	log.Printf("[syncTaskIssue] Issue da tarefa %s criada: %s", task.ID, issueURL)

	err = api.DB.SetTaskIssueURL(ctx, database.SetTaskIssueURLParams{ID: task.ID, IssueUrl: &issueURL})
	if err != nil {
		log.Printf("[syncTaskIssue] Erro ao salvar o link da issue na tarefa %s: %v", task.ID, err)
	}

	return &issueURL
}

func issueDescription(project database.Project, task database.Task) string {
	lines := []string{
		fmt.Sprintf("**Tarefa:** %s", task.Name),
		fmt.Sprintf("**Projeto:** %s", project.Name),
		fmt.Sprintf("**Status:** %s", task.Status),
	}
	if task.Label.Valid && task.Label.String != "" {
		lines = append(lines, fmt.Sprintf("**Etiqueta:** %s", task.Label.String))
	}

	description := strings.Join(lines, "\n")
	if task.Description != "" {
		description += "\n\n" + task.Description
	}
	return description
}
