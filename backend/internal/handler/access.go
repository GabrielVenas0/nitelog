package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"database/sql"
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"
)

// Role names stored by the current schema. The names in docs/RBAC.md
// (NITE_ADMIN, PROJECT_MANAGER, ...) arrive with the new schema.
const (
	globalRoleAdmin  = "Admin"
	globalRoleMember = "Membro"

	projectRoleAdmin  = "admin"
	projectRoleMember = "member"
)

// projectAccess is what a user may do in one project. Roles it does not know
// grant nothing.
type projectAccess struct {
	userID      uuid.UUID
	projectID   uuid.UUID
	globalRole  string
	projectRole string
}

func (a projectAccess) canManage() bool {
	return a.globalRole == globalRoleAdmin || a.projectRole == projectRoleAdmin
}

func (a projectAccess) canRead() bool {
	return a.canManage() || a.projectRole == projectRoleMember
}

func (a projectAccess) canCreateTask() bool {
	return a.canManage() || a.projectRole == projectRoleMember
}

func (a projectAccess) canDeleteTask(task database.Task) bool {
	if a.canManage() {
		return true
	}
	isCreator := task.CreatorID.Valid && task.CreatorID.UUID == a.userID
	return a.projectRole == projectRoleMember && isCreator
}

// requireProjectAccess loads the caller's access to the project and checks that
// they can read it. When it returns false, the error response is already sent.
// A project the caller cannot read gets the same 404 as one that does not
// exist, so the response does not reveal which private projects exist.
func (api *ApiConfig) requireProjectAccess(w http.ResponseWriter, r *http.Request, rawProjectID string) (projectAccess, bool) {
	rawUserID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok {
		respondWithError(w, http.StatusInternalServerError, "Erro interno: usuário não identificado no contexto")
		return projectAccess{}, false
	}

	userID, err := uuid.Parse(rawUserID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar o userUUID")
		return projectAccess{}, false
	}

	projectID, err := uuid.Parse(rawProjectID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID de projeto inválido.")
		return projectAccess{}, false
	}

	row, err := api.DB.GetProjectAccess(r.Context(), database.GetProjectAccessParams{
		ProjectID: projectID,
		UserID:    userID,
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("[requireProjectAccess] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao verificar o acesso ao projeto.")
		return projectAccess{}, false
	}

	access := projectAccess{
		userID:      userID,
		projectID:   projectID,
		globalRole:  row.GlobalRole,
		projectRole: row.ProjectRole.String,
	}

	if !access.canRead() {
		respondWithError(w, http.StatusNotFound, "Projeto não encontrado.")
		return projectAccess{}, false
	}

	return access, true
}
