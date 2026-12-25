package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"encoding/json"
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type projectReq struct {
	Name       string  `json:"name"`
	GithubRepo *string `json:"github_repo"`
	Visibility string  `json:"visibility"`
}

// projectRes is a project with what the person asking may do in it.
type projectRes struct {
	database.Project
	ProjectRole  string `json:"project_role"`
	CanEditTasks bool   `json:"can_edit_tasks"`
	CanManage    bool   `json:"can_manage"`
}

const invalidVisibility = "A visibilidade deve ser PUBLIC ou PRIVATE."

func isVisibility(visibility string) bool {
	return visibility == rbac.VisibilityPublic || visibility == rbac.VisibilityPrivate
}

func (api *ApiConfig) CreateProject(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	user, ok := api.requireUser(w, r)
	if !ok {
		return
	}
	if !canCreateProject(user.GlobalRole) {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para criar projetos.")
		return
	}

	var req projectReq

	tx, err := api.SqlDB.BeginTx(r.Context(), nil)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao iniciar a transação")
	}
	defer func() { _ = tx.Rollback() }()

	qtx := api.DB.WithTx(tx)

	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		respondWithError(w, http.StatusBadRequest, "O campo de nome não pode ser vazio.")
		return
	}

	if len(req.Name) < 3 || len(req.Name) >= 20 {
		respondWithError(w, http.StatusBadRequest, "O nome do projeto deve ter de 4 a 20 caracteres")
		return
	}

	githubRepo, err := normalizeGithubRepo(req.GithubRepo)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.Visibility == "" {
		req.Visibility = rbac.VisibilityPrivate
	}
	if !isVisibility(req.Visibility) {
		respondWithError(w, http.StatusBadRequest, invalidVisibility)
		return
	}

	project, err := qtx.CreateProject(r.Context(), database.CreateProjectParams{
		Name:       req.Name,
		GithubRepo: githubRepo,
		Visibility: req.Visibility,
	})
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == "23505" {
				respondWithError(w, http.StatusConflict, "Já existe um projeto com esse nome.")
				return
			}
		}
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar o projeto.")
		return
	}

	err = qtx.AddProjectMember(r.Context(), database.AddProjectMemberParams{
		ProjectID: project.ID,
		UserID:    user.ID,
		Role:      rbac.ProjectRoleManager,
		Status:    rbac.MembershipActive,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao adicionar um admin ao projeto")
		return
	}

	err = tx.Commit()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar na DB")
		return
	}

	w.WriteHeader(http.StatusCreated)

	err = json.NewEncoder(w).Encode(project)
	if err != nil {
		log.Printf("[CreateProject] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) GetExploreProjects(w http.ResponseWriter, r *http.Request) {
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

	projects, err := api.DB.GetExploreProjects(r.Context(), userUUID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao buscar os projetos")
		return
	}

	w.WriteHeader(http.StatusOK)

	err = json.NewEncoder(w).Encode(projects)
	if err != nil {
		log.Printf("[ListProject] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) GetMyProjects(w http.ResponseWriter, r *http.Request) {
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

	projects, err := api.DB.GetMyProjects(r.Context(), userUUID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao buscar os projetos")
		return
	}

	w.WriteHeader(http.StatusOK)

	err = json.NewEncoder(w).Encode(projects)
	if err != nil {
		log.Printf("[ListProject] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) GetProjectByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	project, err := api.DB.GetProjectById(r.Context(), access.projectID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao buscar o projeto")
		return
	}

	w.WriteHeader(http.StatusOK)

	err = json.NewEncoder(w).Encode(projectRes{
		Project:      project,
		ProjectRole:  access.projectRole,
		CanEditTasks: access.canCreateTask(),
		CanManage:    access.canManage(),
	})
	if err != nil {
		log.Printf("[ListProject] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) UpdateProjectVisibility(w http.ResponseWriter, r *http.Request) {
	access, ok := api.requireProjectAccess(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if !access.canManage() {
		respondWithError(w, http.StatusForbidden, managersOnly)
		return
	}

	var req struct {
		Visibility string `json:"visibility"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	if !isVisibility(req.Visibility) {
		respondWithError(w, http.StatusBadRequest, invalidVisibility)
		return
	}

	project, err := api.DB.UpdateProjectVisibility(r.Context(), database.UpdateProjectVisibilityParams{
		ID:         access.projectID,
		Visibility: req.Visibility,
	})
	if err != nil {
		log.Printf("[UpdateProjectVisibility] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar a visibilidade do projeto.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(project)
}

// func DeleteProject(w http.ResponseWriter, r *http.Request) {
// 	w.Header().Set("Content-Type", "application/json")
// 	mu.Lock()
// 	defer mu.Unlock()

// 	projectID := r.PathValue("id")

// 	for i, v := range projectsDB {
// 		if v.ID == projectID {
// 			projectsDB = projectsDB[:i+copy(projectsDB[i:], projectsDB[i+1:])]
// 			w.WriteHeader(http.StatusNoContent)
// 			return
// 		}
// 	}
// 	respondWithError(w, http.StatusNotFound, "[DeleteProject] Projeto não encontrado.")
// }
