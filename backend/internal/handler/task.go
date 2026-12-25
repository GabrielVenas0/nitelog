package handler

import (
	// "backend/internal/models"
	"backend/internal/database"
	"backend/internal/github"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/google/uuid"
)

type taskReq struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ProjectID string `json:"project_id"`
	CreatorID string `json:"creator_id"`
}

func (api *ApiConfig) CreateTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req taskReq

	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return
	}

	if !access.canCreateTask() {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para criar tarefas neste projeto.")
		return
	}

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		respondWithError(w, http.StatusBadRequest, "O campo de nome não pode ser vazio.")
		return
	}

	if len(req.Name) < 3 || len(req.Name) >= 20 {
		respondWithError(w, http.StatusBadRequest, "O nome da tarefa deve ter de 4 a 20 caracteres")
		return
	}

	params := database.CreateTaskParams{
		Name:      req.Name,
		ProjectID: access.projectID,
		CreatorID: uuid.NullUUID{UUID: access.userID, Valid: true},
	}

	task, err := api.DB.CreateTask(r.Context(), params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a tarefa.")
		return
	}

	res := taskReq{
		ID:        task.ID.String(),
		Name:      task.Name,
		ProjectID: task.ProjectID.String(),
		CreatorID: task.CreatorID.UUID.String(),
	}

	repoName := "nitelog"
	test := "Testando"

	ghService := github.NewService()
	issueURL, err := ghService.GitHubTaskSync(repoName, req.Name, test)
	if err != nil {
		println("Não foi possível criar a issue no GitHub:", err.Error())
	}

	fmt.Print(issueURL)

	w.WriteHeader(http.StatusCreated)
	err = json.NewEncoder(w).Encode(res)
	if err != nil {
		log.Printf("[CreateTask] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) ListProjectTasks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return
	}

	tasks, err := api.DB.ListProjectTasks(r.Context(), access.projectID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Erro ao buscar as tarefas")
		return
	}

	w.WriteHeader(http.StatusOK)

	err = json.NewEncoder(w).Encode(tasks)
	if err != nil {
		log.Printf("[ListProject] Erro ao encodar %v", err)
		return
	}
}

func (api *ApiConfig) DeleteTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return
	}

	taskUUID, err := uuid.Parse(r.PathValue("task_id"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID de tarefa inválido.")
		return
	}

	task, err := api.DB.GetProjectTask(r.Context(), database.GetProjectTaskParams{
		ID:        taskUUID,
		ProjectID: access.projectID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, http.StatusNotFound, "Tarefa não encontrada.")
		return
	}
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar a tarefa.")
		return
	}

	if !access.canDeleteTask(task) {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para excluir esta tarefa.")
		return
	}

	err = api.DB.DeleteProjectTask(r.Context(), database.DeleteProjectTaskParams{
		ID:        task.ID,
		ProjectID: access.projectID,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao deletar a tarefa.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
