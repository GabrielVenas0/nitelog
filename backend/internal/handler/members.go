package handler

import (
	"backend/internal/database"
	"backend/internal/rbac"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
)

const (
	managersOnly = "Apenas gerentes do projeto podem fazer isso."
	notAMember   = "Esta pessoa não participa mais do projeto."
)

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

// GetMyProjectInvitations returns the projects that invited the caller.
func (api *ApiConfig) GetMyProjectInvitations(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	invitations, err := api.DB.ListMyProjectInvitations(r.Context(), userID)
	if err != nil {
		log.Printf("[GetMyProjectInvitations] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar os convites.")
		return
	}
	respondWithList(w, invitations)
}

type membershipRes struct {
	// ProjectName is empty when the caller may not see the project.
	ProjectName string `json:"project_name"`
	Visibility  string `json:"visibility"`
	Status      string `json:"status"`
}

// GetMembership tells someone with the link of a project how they relate to it,
// so they can ask to join a PRIVATE one. Whoever has the link learns that the
// project exists, but its name only after an invitation.
func (api *ApiConfig) GetMembership(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}

	access, err := loadProjectAccess(r.Context(), api.DB, userID, projectID)
	if err != nil {
		log.Printf("[GetMembership] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao verificar o acesso ao projeto.")
		return
	}
	if access.visibility == "" {
		respondWithError(w, http.StatusNotFound, projectNotFound)
		return
	}

	res := membershipRes{Visibility: access.visibility, Status: access.membershipStatus}
	if access.canRead() || access.membershipStatus == rbac.MembershipInvited {
		res.ProjectName = access.projectName
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// JoinProject accepts an invitation, enters a PUBLIC project or asks to enter a
// PRIVATE one. Everyone comes in as MEMBER, even a former manager.
func (api *ApiConfig) JoinProject(w http.ResponseWriter, r *http.Request) {
	api.changeMembership(w, r, func(c membershipChange) error {
		status := rbac.MembershipPending
		switch {
		case c.membershipStatus == rbac.MembershipActive:
			return refuse(http.StatusConflict, "Você já participa deste projeto.")
		case c.membershipStatus == rbac.MembershipInvited, c.isNiteAdmin():
			status = rbac.MembershipActive
		case c.membershipStatus == rbac.MembershipRemoved:
			return refuse(http.StatusForbidden, "Você foi removido deste projeto e só pode voltar com um convite.")
		case c.visibility == rbac.VisibilityPublic:
			status = rbac.MembershipActive
		case c.membershipStatus == rbac.MembershipPending:
			return refuse(http.StatusConflict, "Seu pedido já está aguardando aprovação.")
		}
		return c.set(c.userID, rbac.ProjectRoleMember, status)
	})
}

func (api *ApiConfig) LeaveProject(w http.ResponseWriter, r *http.Request) {
	api.changeMembership(w, r, func(c membershipChange) error {
		me, err := c.member(c.userID, rbac.MembershipActive, "Você não participa deste projeto.")
		if err != nil {
			return err
		}
		if err := c.checkManagerRemains(c.userID, me); err != nil {
			return err
		}
		return c.set(c.userID, me.Role, rbac.MembershipLeft)
	})
}

func (api *ApiConfig) DeclineProjectInvitation(w http.ResponseWriter, r *http.Request) {
	api.changeMembership(w, r, func(c membershipChange) error {
		return c.withdraw(c.userID, rbac.MembershipInvited, "Este convite não está mais aberto.")
	})
}

func (api *ApiConfig) CancelJoinRequest(w http.ResponseWriter, r *http.Request) {
	api.changeMembership(w, r, func(c membershipChange) error {
		return c.withdraw(c.userID, rbac.MembershipPending, "Este pedido não está mais aberto.")
	})
}

// InviteMember invites an account by username. Someone who already asked to join
// gets in at once, because both sides agree.
func (api *ApiConfig) InviteMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}

	api.manageMembers(w, r, func(c membershipChange) error {
		user, err := c.q.GetUserByUsername(c.ctx, strings.TrimSpace(req.Username))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || user.DeactivatedAt.Valid || !user.ApprovedAt.Valid {
			return refuse(http.StatusNotFound, "Não há conta ativa com este nome de usuário.")
		}

		current, err := c.q.GetProjectMember(c.ctx, database.GetProjectMemberParams{ProjectID: c.projectID, UserID: user.ID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		switch current.Status {
		case rbac.MembershipActive:
			return refuse(http.StatusConflict, "Esta pessoa já participa do projeto.")
		case rbac.MembershipInvited:
			return refuse(http.StatusConflict, "Esta pessoa já foi convidada.")
		case rbac.MembershipPending:
			return c.set(user.ID, rbac.ProjectRoleMember, rbac.MembershipActive)
		}
		return c.set(user.ID, rbac.ProjectRoleMember, rbac.MembershipInvited)
	})
}

func (api *ApiConfig) CancelProjectInvitation(w http.ResponseWriter, r *http.Request) {
	api.manageMember(w, r, func(c membershipChange, userID uuid.UUID) error {
		return c.withdraw(userID, rbac.MembershipInvited, "Este convite não está mais aberto.")
	})
}

func (api *ApiConfig) ApproveJoinRequest(w http.ResponseWriter, r *http.Request) {
	api.manageMember(w, r, func(c membershipChange, userID uuid.UUID) error {
		if _, err := c.member(userID, rbac.MembershipPending, "Este pedido não está mais aberto."); err != nil {
			return err
		}
		return c.set(userID, rbac.ProjectRoleMember, rbac.MembershipActive)
	})
}

func (api *ApiConfig) RejectJoinRequest(w http.ResponseWriter, r *http.Request) {
	api.manageMember(w, r, func(c membershipChange, userID uuid.UUID) error {
		return c.withdraw(userID, rbac.MembershipPending, "Este pedido não está mais aberto.")
	})
}

func (api *ApiConfig) UpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	if req.Role != rbac.ProjectRoleManager && req.Role != rbac.ProjectRoleMember {
		respondWithError(w, http.StatusBadRequest, "Papel inválido.")
		return
	}

	api.manageMember(w, r, func(c membershipChange, userID uuid.UUID) error {
		member, err := c.member(userID, rbac.MembershipActive, notAMember)
		if err != nil {
			return err
		}
		if req.Role != rbac.ProjectRoleManager {
			if err := c.checkManagerRemains(userID, member); err != nil {
				return err
			}
		}
		return c.set(userID, req.Role, rbac.MembershipActive)
	})
}

func (api *ApiConfig) RemoveMember(w http.ResponseWriter, r *http.Request) {
	api.manageMember(w, r, func(c membershipChange, userID uuid.UUID) error {
		if userID == c.userID {
			return refuse(http.StatusConflict, "Para deixar o projeto, use a opção de sair. Assim você pode voltar sem convite.")
		}
		member, err := c.member(userID, rbac.MembershipActive, notAMember)
		if err != nil {
			return err
		}
		if err := c.checkManagerRemains(userID, member); err != nil {
			return err
		}
		return c.set(userID, member.Role, rbac.MembershipRemoved)
	})
}

// requestError is a change that the rules refuse, with the answer to send.
type requestError struct {
	status  int
	message string
}

func (e requestError) Error() string { return e.message }

func refuse(status int, message string) error { return requestError{status, message} }

// membershipChange is one change to the members of a project. It runs while the
// project is locked, with the caller's access read after the lock.
type membershipChange struct {
	projectAccess
	ctx context.Context
	q   *database.Queries
}

// changeMembership runs a change that callers make to their own membership,
// which includes people who cannot read the project yet.
func (api *ApiConfig) changeMembership(w http.ResponseWriter, r *http.Request, change func(membershipChange) error) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}

	err := api.inLockedProject(r.Context(), userID, projectID, change)
	var refused requestError
	if errors.As(err, &refused) {
		respondWithError(w, refused.status, refused.message)
		return
	}
	if err != nil {
		log.Printf("[changeMembership] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar a alteração.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *ApiConfig) inLockedProject(ctx context.Context, userID, projectID uuid.UUID, change func(membershipChange) error) error {
	tx, err := api.SqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := api.DB.WithTx(tx)

	if _, err := q.LockProject(ctx, projectID); errors.Is(err, sql.ErrNoRows) {
		return refuse(http.StatusNotFound, projectNotFound)
	} else if err != nil {
		return err
	}
	access, err := loadProjectAccess(ctx, q, userID, projectID)
	if err != nil {
		return err
	}
	if err := change(membershipChange{access, ctx, q}); err != nil {
		return err
	}
	return tx.Commit()
}

// manageMembers runs a change that only those who manage the project can make.
func (api *ApiConfig) manageMembers(w http.ResponseWriter, r *http.Request, change func(membershipChange) error) {
	api.changeMembership(w, r, func(c membershipChange) error {
		if !c.canRead() {
			return refuse(http.StatusNotFound, projectNotFound)
		}
		if !c.canManage() {
			return refuse(http.StatusForbidden, managersOnly)
		}
		return change(c)
	})
}

// manageMember is manageMembers for the person named in the path.
func (api *ApiConfig) manageMember(w http.ResponseWriter, r *http.Request, change func(membershipChange, uuid.UUID) error) {
	userID, err := uuid.Parse(r.PathValue("user_id"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido.")
		return
	}
	api.manageMembers(w, r, func(c membershipChange) error { return change(c, userID) })
}

// member returns the user's membership, refused with message unless it has the
// given status.
func (c membershipChange) member(userID uuid.UUID, status, message string) (database.GetProjectMemberRow, error) {
	member, err := c.q.GetProjectMember(c.ctx, database.GetProjectMemberParams{ProjectID: c.projectID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) || (err == nil && member.Status != status) {
		return member, refuse(http.StatusNotFound, message)
	}
	return member, err
}

func (c membershipChange) set(userID uuid.UUID, role, status string) error {
	return c.q.SetProjectMember(c.ctx, database.SetProjectMemberParams{
		ProjectID: c.projectID, UserID: userID, Role: role, Status: status,
	})
}

// withdraw ends an invitation or a request that is still open. Someone who had
// been removed is REMOVED again, and anyone else is back to no membership.
func (c membershipChange) withdraw(userID uuid.UUID, status, message string) error {
	member, err := c.member(userID, status, message)
	if err != nil {
		return err
	}
	if member.RemovedAt.Valid {
		return c.set(userID, member.Role, rbac.MembershipRemoved)
	}
	return c.q.DeleteProjectMember(c.ctx, database.DeleteProjectMemberParams{ProjectID: c.projectID, UserID: userID})
}

// checkManagerRemains refuses to take away the last manager of the project,
// unless a NITE_ADMIN does it.
func (c membershipChange) checkManagerRemains(userID uuid.UUID, member database.GetProjectMemberRow) error {
	if c.isNiteAdmin() || member.Role != rbac.ProjectRoleManager {
		return nil
	}
	remains, err := c.q.HasOtherManager(c.ctx, database.HasOtherManagerParams{ProjectID: c.projectID, UserID: userID})
	if err != nil {
		return err
	}
	if !remains {
		return refuse(http.StatusConflict, "O projeto precisa de pelo menos um gerente. Escolha outro gerente antes.")
	}
	return nil
}
