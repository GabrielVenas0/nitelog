package handler

import (
	"backend/internal/database"
	"backend/internal/rbac"
	"backend/internal/token"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	pqUniqueViolation     = "23505"
	pqForeignKeyViolation = "23503"

	adminsOnly        = "Apenas administradores podem fazer isso."
	invalidInvitation = "Este convite não existe, já foi usado ou expirou."
)

func isPqError(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}

// isEmail accepts only a bare address that fits the column, not "Ana <ana@nite.org>".
func isEmail(email string) bool {
	parsed, err := mail.ParseAddress(email)
	return err == nil && parsed.Address == email && len(email) <= 255
}

// RequireAdmin lets a request through only for a NITE_ADMIN. It runs after the
// auth middleware, which puts the user in the request context.
func (api *ApiConfig) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := api.requireUser(w, r)
		if !ok {
			return
		}
		if user.GlobalRole != rbac.GlobalRoleNiteAdmin {
			respondWithError(w, http.StatusForbidden, adminsOnly)
			return
		}
		next(w, r)
	}
}

// ListRegistrations returns the accounts waiting for approval, oldest first.
func (api *ApiConfig) ListRegistrations(w http.ResponseWriter, r *http.Request) {
	users, err := api.DB.ListPendingUsers(r.Context())
	if err != nil {
		log.Printf("[ListRegistrations] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar os cadastros.")
		return
	}
	respondWithList(w, users)
}

func (api *ApiConfig) ApproveRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	approved, err := api.DB.ApproveUser(r.Context(), id)
	respondToChange(w, approved, err, "Este cadastro não está mais aguardando aprovação.")
}

// RejectRegistration deletes an account that was never approved, which frees its
// username and email.
func (api *ApiConfig) RejectRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	deleted, err := api.DB.DeletePendingUser(r.Context(), id)
	if isPqError(err, pqForeignKeyViolation) {
		respondWithError(w, http.StatusConflict, "Esta conta já tem histórico no Nitelog e não pode ser excluída.")
		return
	}
	respondToChange(w, deleted, err, "Este cadastro não está mais aguardando aprovação.")
}

func (api *ApiConfig) ListInvitations(w http.ResponseWriter, r *http.Request) {
	invitations, err := api.DB.ListOpenInvitations(r.Context())
	if err != nil {
		log.Printf("[ListInvitations] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar os convites.")
		return
	}
	respondWithList(w, invitations)
}

type invitationReq struct {
	Email string `json:"email"`
}

type invitationRes struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
	// Token is returned only here: the database keeps just its hash.
	Token string `json:"token"`
}

func (api *ApiConfig) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	adminID, ok := requestUserID(w, r)
	if !ok {
		return
	}

	var req invitationReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	email := strings.TrimSpace(req.Email)
	if !isEmail(email) {
		respondWithError(w, http.StatusBadRequest, "Informe um e-mail válido.")
		return
	}

	exists, err := api.DB.UserEmailExists(r.Context(), email)
	if err != nil {
		log.Printf("[CreateInvitation] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar o convite.")
		return
	}
	if exists {
		respondWithError(w, http.StatusConflict, "Já existe uma conta com este e-mail, ativa ou aguardando aprovação.")
		return
	}

	invitationToken, err := token.New()
	if err != nil {
		log.Printf("[CreateInvitation] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar o convite.")
		return
	}
	invitation, err := api.DB.SaveInvitation(r.Context(), database.SaveInvitationParams{
		TokenHash: token.Hash(invitationToken),
		Email:     email,
		CreatedBy: adminID,
	})
	if err != nil {
		log.Printf("[CreateInvitation] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar o convite.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(invitationRes{
		ID:        invitation.ID,
		Email:     invitation.Email,
		ExpiresAt: invitation.ExpiresAt,
		Token:     invitationToken,
	})
}

func (api *ApiConfig) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	deleted, err := api.DB.DeleteOpenInvitation(r.Context(), id)
	respondToChange(w, deleted, err, "Este convite não está mais aberto.")
}

// GetInvitation tells the registration page which email an invitation is for.
// It needs no session: whoever has the token has the invitation.
func (api *ApiConfig) GetInvitation(w http.ResponseWriter, r *http.Request) {
	email, err := api.DB.GetOpenInvitationEmail(r.Context(), token.Hash(r.PathValue("token")))
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, http.StatusNotFound, invalidInvitation)
		return
	}
	if err != nil {
		log.Printf("[GetInvitation] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao verificar o convite.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"email": email})
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido.")
		return uuid.Nil, false
	}
	return id, true
}

// respondWithList encodes an empty list as [], not null.
func respondWithList[T any](w http.ResponseWriter, items []T) {
	if items == nil {
		items = []T{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// respondToChange answers a change to one row. No affected row means that the
// row is gone or that another admin handled it first.
func respondToChange(w http.ResponseWriter, affected int64, err error, notFound string) {
	if err != nil {
		log.Printf("[respondToChange] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao salvar a alteração.")
		return
	}
	if affected == 0 {
		respondWithError(w, http.StatusNotFound, notFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
