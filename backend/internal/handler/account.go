package handler

import (
	"backend/internal/database"
	"backend/internal/rbac"
	"encoding/json"
	"log"
	"net/http"
	"slices"

	"github.com/google/uuid"
)

const accountNotFound = "Esta conta não existe ou já foi alterada."

type accountRes struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	GlobalRole  string    `json:"global_role"`
	Deactivated bool      `json:"deactivated"`
}

// ListAccounts returns every approved account, deactivated ones included.
func (api *ApiConfig) ListAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := api.DB.ListAccounts(r.Context())
	if err != nil {
		log.Printf("[ListAccounts] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar as contas.")
		return
	}

	accounts := make([]accountRes, len(rows))
	for i, a := range rows {
		accounts[i] = accountRes{a.ID, a.Username, a.Email, a.GlobalRole, a.DeactivatedAt.Valid}
	}
	respondWithList(w, accounts)
}

// DeactivateAccount ends the person's access and every open session.
func (api *ApiConfig) DeactivateAccount(w http.ResponseWriter, r *http.Request) {
	api.changeOtherAccount(w, r, func(q *database.Queries, id uuid.UUID) (int64, error) {
		if err := q.DeleteUserSessions(r.Context(), id); err != nil {
			return 0, err
		}
		return q.DeactivateUser(r.Context(), id)
	})
}

// ReactivateAccount gives the same account back. The person logs in again.
func (api *ApiConfig) ReactivateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	reactivated, err := api.DB.ReactivateUser(r.Context(), id)
	respondToChange(w, reactivated, err, accountNotFound)
}

func (api *ApiConfig) UpdateGlobalRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GlobalRole string `json:"global_role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	if req.GlobalRole != rbac.GlobalRoleMember && req.GlobalRole != rbac.GlobalRoleNiteAdmin {
		respondWithError(w, http.StatusBadRequest, "Papel inválido.")
		return
	}

	api.changeOtherAccount(w, r, func(q *database.Queries, id uuid.UUID) (int64, error) {
		return q.SetGlobalRole(r.Context(), database.SetGlobalRoleParams{ID: id, GlobalRole: req.GlobalRole})
	})
}

// changeOtherAccount runs a change that could take away an admin. Admins cannot
// change their own account, and the lock stops two admins from removing each
// other at the same moment, so at least one active admin always remains.
func (api *ApiConfig) changeOtherAccount(w http.ResponseWriter, r *http.Request, change func(*database.Queries, uuid.UUID) (int64, error)) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	adminID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	if id == adminID {
		respondWithError(w, http.StatusConflict, "Você não pode desativar sua própria conta nem mudar seu próprio papel. Peça a outro administrador.")
		return
	}

	tx, err := api.SqlDB.BeginTx(r.Context(), nil)
	if err != nil {
		respondToChange(w, 0, err, "")
		return
	}
	defer func() { _ = tx.Rollback() }()
	qtx := api.DB.WithTx(tx)

	admins, err := qtx.LockActiveAdmins(r.Context())
	if err != nil {
		respondToChange(w, 0, err, "")
		return
	}
	if !slices.Contains(admins, adminID) {
		respondWithError(w, http.StatusForbidden, adminsOnly)
		return
	}

	changed, err := change(qtx, id)
	if err == nil && changed > 0 {
		err = tx.Commit()
	}
	respondToChange(w, changed, err, accountNotFound)
}
