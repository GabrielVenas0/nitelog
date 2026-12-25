package handler

import (
	"backend/internal/database"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	minTaskName        = 3
	maxTaskName        = 100 // the size of tasks.name
	maxTaskDescription = 5000
)

// taskStatuses are the columns of the board, in order. The values must match the
// CHECK constraint in sql/schema.
var taskStatuses = []string{"Não iniciado", "Em andamento", "Concluído"}

type taskReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type taskStatusReq struct {
	Status string `json:"status"`
}

// decodeTask reads the fields a person writes in a task. When it returns false,
// the error response is already sent.
func decodeTask(w http.ResponseWriter, r *http.Request) (taskReq, bool) {
	var req taskReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return taskReq{}, false
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)

	if req.Name == "" {
		respondWithError(w, http.StatusBadRequest, "O campo de nome não pode ser vazio.")
		return taskReq{}, false
	}
	if n := utf8.RuneCountInString(req.Name); n < minTaskName || n > maxTaskName {
		respondWithError(w, http.StatusBadRequest, "O nome da tarefa deve ter de 3 a 100 caracteres.")
		return taskReq{}, false
	}
	if utf8.RuneCountInString(req.Description) > maxTaskDescription {
		respondWithError(w, http.StatusBadRequest, "A descrição da tarefa deve ter no máximo 5000 caracteres.")
		return taskReq{}, false
	}
	return req, true
}

// requireEditableTask loads the task in the path and checks that the caller may
// update it. When it returns false, the error response is already sent.
func (api *ApiConfig) requireEditableTask(w http.ResponseWriter, r *http.Request) (database.Task, bool) {
	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return database.Task{}, false
	}
	if !access.canUpdateTask() {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para alterar tarefas neste projeto.")
		return database.Task{}, false
	}
	return api.requireTask(w, r, access)
}

// requireTask loads the task in the path, which must belong to the project.
// When it returns false, the error response is already sent.
func (api *ApiConfig) requireTask(w http.ResponseWriter, r *http.Request, access projectAccess) (database.Task, bool) {
	taskID, err := uuid.Parse(r.PathValue("task_id"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID de tarefa inválido.")
		return database.Task{}, false
	}

	task, err := api.DB.GetProjectTask(r.Context(), database.GetProjectTaskParams{
		ID:        taskID,
		ProjectID: access.projectID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, http.StatusNotFound, "Tarefa não encontrada.")
		return database.Task{}, false
	}
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar a tarefa.")
		return database.Task{}, false
	}
	return task, true
}

// respondWithUpdatedTask answers with the result of an update. The task can be
// deleted between the check and the update, so no row is a 404 here too.
func respondWithUpdatedTask(w http.ResponseWriter, task database.Task, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, http.StatusNotFound, "Tarefa não encontrada.")
		return
	}
	if err != nil {
		log.Printf("[respondWithUpdatedTask] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar a tarefa.")
		return
	}
	if err := json.NewEncoder(w).Encode(task); err != nil {
		log.Printf("[respondWithUpdatedTask] Erro ao encodar %v", err)
	}
}

func (api *ApiConfig) CreateTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return
	}

	if !access.canCreateTask() {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para criar tarefas neste projeto.")
		return
	}

	req, ok := decodeTask(w, r)
	if !ok {
		return
	}

	params := database.CreateTaskParams{
		Name:        req.Name,
		Description: req.Description,
		ProjectID:   access.projectID,
		CreatorID:   uuid.NullUUID{UUID: access.userID, Valid: true},
	}

	task, err := api.DB.CreateTask(r.Context(), params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a tarefa.")
		return
	}

	task.IssueUrl = api.syncTaskIssue(r.Context(), task)

	w.WriteHeader(http.StatusCreated)
	err = json.NewEncoder(w).Encode(task)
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

// UpdateTask changes the name and the description of a task.
func (api *ApiConfig) UpdateTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	task, ok := api.requireEditableTask(w, r)
	if !ok {
		return
	}

	req, ok := decodeTask(w, r)
	if !ok {
		return
	}

	updated, err := api.DB.UpdateProjectTask(r.Context(), database.UpdateProjectTaskParams{
		ID:          task.ID,
		ProjectID:   task.ProjectID,
		Name:        req.Name,
		Description: req.Description,
	})
	respondWithUpdatedTask(w, updated, err)
}

// UpdateTaskStatus moves a task to another column of the board.
func (api *ApiConfig) UpdateTaskStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	task, ok := api.requireEditableTask(w, r)
	if !ok {
		return
	}

	var req taskStatusReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	if !slices.Contains(taskStatuses, req.Status) {
		respondWithError(w, http.StatusBadRequest, "Status de tarefa inválido.")
		return
	}

	updated, err := api.DB.UpdateProjectTaskStatus(r.Context(), database.UpdateProjectTaskStatusParams{
		ID:        task.ID,
		ProjectID: task.ProjectID,
		Status:    req.Status,
	})
	respondWithUpdatedTask(w, updated, err)
}

func (api *ApiConfig) DeleteTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	access, ok := api.requireProjectAccess(w, r, r.PathValue("project_id"))
	if !ok {
		return
	}

	task, ok := api.requireTask(w, r, access)
	if !ok {
		return
	}

	if !access.canDeleteTask(task) {
		respondWithError(w, http.StatusForbidden, "Você não tem permissão para excluir esta tarefa.")
		return
	}

	err := api.DB.DeleteProjectTask(r.Context(), database.DeleteProjectTaskParams{
		ID:        task.ID,
		ProjectID: access.projectID,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao deletar a tarefa.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
