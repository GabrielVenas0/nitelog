package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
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

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok {
		respondWithError(w, http.StatusInternalServerError, "Erro interno: usuário não identificado no contexto")
		return
	}

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar o userUUID")
		return
	}

	projectUUID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao gerar o projectUUID")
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
		GithubRepo: githubRepo,
		ProjectID:  projectUUID,
		UserID:     userUUID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, http.StatusNotFound, "Projeto não encontrado ou sem permissão para alterá-lo.")
		return
	}
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar o repositório do projeto.")
		return
	}

	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(project); err != nil {
		log.Printf("[UpdateProjectRepository] Erro ao encodar %v", err)
	}
}

// syncTaskIssue cria a issue da tarefa no repositório do projeto dela.
// A tarefa já foi salva, então uma falha aqui é registrada e não desfaz a criação.
func (api *ApiConfig) syncTaskIssue(ctx context.Context, task database.Task) {
	// Se o cliente desconectar agora, a issue ainda precisa ser criada.
	ctx = context.WithoutCancel(ctx)

	project, err := api.DB.GetProjectById(ctx, task.ProjectID)
	if err != nil {
		log.Printf("[syncTaskIssue] Erro ao buscar o projeto da tarefa %s: %v", task.ID, err)
		return
	}

	if project.GithubRepo == nil || *project.GithubRepo == "" {
		return
	}

	issueURL, err := api.Issues.GitHubTaskSync(ctx, *project.GithubRepo, task.Name, issueDescription(project, task))
	if err != nil {
		log.Printf("[syncTaskIssue] Não foi possível criar a issue da tarefa %s: %v", task.ID, err)
		return
	}

	log.Printf("[syncTaskIssue] Issue da tarefa %s criada: %s", task.ID, issueURL)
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

	return strings.Join(lines, "\n")
}
