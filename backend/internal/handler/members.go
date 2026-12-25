package handler

import (
	"backend/internal/database"
	"backend/internal/rbac"
	"log"
	"net/http"
	"slices"
)

const managersOnly = "Apenas gerentes do projeto podem fazer isso."

// ListProjectMembers returns the ACTIVE members to anyone who can read the
// project. Invitations and requests are shown only to those who manage them.
func (api *ApiConfig) ListProjectMembers(w http.ResponseWriter, r *http.Request) {
	access, ok := api.requireProjectAccess(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	members, err := api.DB.ListProjectMembers(r.Context(), access.projectID)
	if err != nil {
		log.Printf("[ListProjectMembers] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar os membros do projeto.")
		return
	}
	if !access.canManage() {
		members = slices.DeleteFunc(members, func(m database.ListProjectMembersRow) bool {
			return m.Status != rbac.MembershipActive
		})
	}
	respondWithList(w, members)
}
