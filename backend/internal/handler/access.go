package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"slices"

	"github.com/google/uuid"
)

const projectNotFound = "Projeto não encontrado."

// projectAccess is what a user may do in one project, following docs/RBAC.md.
// membershipStatus is empty when the user never had one, and projectRole is
// empty unless it is ACTIVE.
type projectAccess struct {
	userID           uuid.UUID
	projectID        uuid.UUID
	projectName      string
	visibility       string
	globalRole       string
	membershipStatus string
	projectRole      string
}

func (a projectAccess) isNiteAdmin() bool {
	return a.globalRole == rbac.GlobalRoleNiteAdmin
}

// canRead lets anyone see a PUBLIC project. A PRIVATE one needs an ACTIVE
// membership.
func (a projectAccess) canRead() bool {
	if a.isNiteAdmin() || a.visibility == rbac.VisibilityPublic {
		return true
	}
	return a.projectRole != "" && a.globalRole == rbac.GlobalRoleMember
}

// hasWriteRole reports whether the user has one of the given project roles.
func (a projectAccess) hasWriteRole(roles ...string) bool {
	return a.globalRole == rbac.GlobalRoleMember && slices.Contains(roles, a.projectRole)
}

func (a projectAccess) canCreateTask() bool {
	return a.isNiteAdmin() || a.hasWriteRole(rbac.ProjectRoleManager, rbac.ProjectRoleMember)
}

// canUpdateTask covers task.update and task.transition, which the same roles have.
func (a projectAccess) canUpdateTask() bool {
	return a.isNiteAdmin() || a.hasWriteRole(rbac.ProjectRoleManager, rbac.ProjectRoleMember)
}

func (a projectAccess) canDeleteTask(task database.Task) bool {
	if a.isNiteAdmin() || a.hasWriteRole(rbac.ProjectRoleManager) {
		return true
	}
	isCreator := task.CreatorID.Valid && task.CreatorID.UUID == a.userID
	return isCreator && a.hasWriteRole(rbac.ProjectRoleMember)
}

// canManage covers the settings and the members of the project.
func (a projectAccess) canManage() bool {
	return a.isNiteAdmin() || a.hasWriteRole(rbac.ProjectRoleManager)
}

func canCreateProject(globalRole string) bool {
	return globalRole == rbac.GlobalRoleMember || globalRole == rbac.GlobalRoleNiteAdmin
}

// requireUser loads the user making the request. When it returns false, the
// error response is already sent.
func (api *ApiConfig) requireUser(w http.ResponseWriter, r *http.Request) (database.GetUserByIDRow, bool) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return database.GetUserByIDRow{}, false
	}

	user, err := api.DB.GetUserByID(r.Context(), userID)
	if err != nil {
		log.Printf("[requireUser] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar o usuário.")
		return database.GetUserByIDRow{}, false
	}
	return user, true
}

func requestUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	rawUserID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok {
		respondWithError(w, http.StatusInternalServerError, "Erro interno: usuário não identificado no contexto")
		return uuid.Nil, false
	}

	userID, err := uuid.Parse(rawUserID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar o userUUID")
		return uuid.Nil, false
	}
	return userID, true
}

// loadProjectAccess gives no access, rather than an error, when the project or
// the user does not exist.
func loadProjectAccess(ctx context.Context, q *database.Queries, userID, projectID uuid.UUID) (projectAccess, error) {
	row, err := q.GetProjectAccess(ctx, database.GetProjectAccessParams{
		ProjectID: projectID,
		UserID:    userID,
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return projectAccess{}, err
	}

	access := projectAccess{
		userID:           userID,
		projectID:        projectID,
		projectName:      row.Name,
		visibility:       row.Visibility,
		globalRole:       row.GlobalRole,
		membershipStatus: row.MembershipStatus.String,
	}
	if access.membershipStatus == rbac.MembershipActive {
		access.projectRole = row.ProjectRole.String
	}
	return access, nil
}

// requireProjectAccess loads the caller's access to the project and checks that
// they can read it. When it returns false, the error response is already sent.
// A project the caller cannot read gets the same 404 as one that does not
// exist, so the response does not reveal which private projects exist.
func (api *ApiConfig) requireProjectAccess(w http.ResponseWriter, r *http.Request, rawProjectID string) (projectAccess, bool) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return projectAccess{}, false
	}

	projectID, err := uuid.Parse(rawProjectID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID de projeto inválido.")
		return projectAccess{}, false
	}

	access, err := loadProjectAccess(r.Context(), api.DB, userID, projectID)
	if err != nil {
		log.Printf("[requireProjectAccess] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao verificar o acesso ao projeto.")
		return projectAccess{}, false
	}

	if !access.canRead() {
		respondWithError(w, http.StatusNotFound, projectNotFound)
		return projectAccess{}, false
	}

	return access, true
}
