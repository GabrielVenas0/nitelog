package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"backend/internal/token"
	"backend/internal/utils"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type userReq struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userRes struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	GlobalRole string `json:"global_role"`
}

const (
	minPasswordLength = 8
	maxPasswordLength = 24
	maxUsernameLength = 100
)

type registerReq struct {
	userReq
	// InvitationToken is empty when the person registers without an invitation.
	InvitationToken string `json:"invitation_token"`
}

// Register creates an account. With an invitation the account can be used right
// away and gets a session. Without one it waits for a NITE_ADMIN.
func (api *ApiConfig) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if wait := api.Limits.register.Take(clientAddress(r)); wait > 0 {
		respondTooManyAttempts(w, wait)
		return
	}

	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return
	}
	invited := req.InvitationToken != ""

	username := strings.TrimSpace(req.Username)
	if username == "" || utf8.RuneCountInString(username) > maxUsernameLength {
		respondWithError(w, http.StatusBadRequest, fmt.Sprintf("Informe um nome de usuário de até %d caracteres.", maxUsernameLength))
		return
	}

	email := strings.TrimSpace(req.Email)
	// An invited account uses the email of the invitation, not the one sent here.
	if !invited && !isEmail(email) {
		respondWithError(w, http.StatusBadRequest, "Informe um e-mail válido.")
		return
	}

	if len(req.Password) < minPasswordLength || len(req.Password) > maxPasswordLength {
		respondWithError(w, http.StatusBadRequest, fmt.Sprintf("A senha deve ter entre %d e %d caracteres.", minPasswordLength, maxPasswordLength))
		return
	}

	hashedPass, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("[Register] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a conta.")
		return
	}

	// The invitation is only spent if the account is created.
	tx, err := api.SqlDB.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("[Register] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a conta.")
		return
	}
	defer func() { _ = tx.Rollback() }()
	qtx := api.DB.WithTx(tx)

	if invited {
		email, err = qtx.UseInvitation(r.Context(), token.Hash(req.InvitationToken))
		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, http.StatusNotFound, invalidInvitation)
			return
		}
		if err != nil {
			log.Printf("[Register] %v", err)
			respondWithError(w, http.StatusInternalServerError, "Erro ao verificar o convite.")
			return
		}
	}

	user, err := qtx.CreateUser(r.Context(), database.CreateUserParams{
		Username:     username,
		Email:        email,
		PasswordHash: string(hashedPass),
		GlobalRole:   rbac.GlobalRoleMember,
		ApprovedAt:   sql.NullTime{Time: time.Now(), Valid: invited},
	})
	if isPqError(err, pqUniqueViolation) {
		respondWithError(w, http.StatusConflict, "Este nome de usuário ou e-mail já está em uso.")
		return
	}
	if err != nil {
		log.Printf("[Register] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a conta.")
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("[Register] %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao criar a conta.")
		return
	}

	if !invited {
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "PENDING"})
		return
	}

	sessionToken, err := api.Sessions.Create(r.Context(), user.ID)
	if err != nil {
		log.Printf("failed to create session: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Conta criada, mas houve um erro ao entrar. Faça login.")
		return
	}

	http.SetCookie(w, utils.GenerateAuthCookie(sessionToken))
	w.WriteHeader(http.StatusCreated)

	_ = json.NewEncoder(w).Encode(userRes{
		ID:         user.ID.String(),
		Username:   user.Username,
		Email:      user.Email,
		GlobalRole: user.GlobalRole,
	})
}

func (api *ApiConfig) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req userReq

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// No account has a longer name, so do not keep it in the limiter.
	if utf8.RuneCountInString(req.Username) > maxUsernameLength {
		respondWithError(w, http.StatusUnauthorized, "Credenciais inválidas.")
		return
	}

	address := clientAddress(r)
	if wait := api.Limits.takeLogin(address, req.Username); wait > 0 {
		respondTooManyAttempts(w, wait)
		return
	}

	user, err := api.DB.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Credenciais inválidas.")
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password))
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Credenciais inválidas.")
		return
	}

	api.Limits.refundLogin(address, req.Username)

	if user.DeactivatedAt.Valid {
		respondWithError(w, http.StatusForbidden, "Esta conta está desativada.")
		return
	}

	if !user.ApprovedAt.Valid {
		respondWithError(w, http.StatusForbidden, "Sua conta aguarda a aprovação de um administrador.")
		return
	}

	sessionToken, err := api.Sessions.Create(r.Context(), user.ID)
	if err != nil {
		log.Printf("failed to create session: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar autenticação.")
		return
	}

	cookie := utils.GenerateAuthCookie(sessionToken)

	http.SetCookie(w, cookie)

	w.WriteHeader(http.StatusOK)
}

// Logout does not require a valid session, so an expired cookie is cleared too.
func (api *ApiConfig) Logout(w http.ResponseWriter, r *http.Request) {
	if current, err := r.Cookie(utils.SessionCookieName); err == nil {
		if err := api.Sessions.Delete(r.Context(), current.Value); err != nil {
			log.Printf("failed to delete session: %v", err)
			respondWithError(w, http.StatusInternalServerError, "Erro ao sair da conta.")
			return
		}
	}

	cookie := utils.GenerateLogoutCookie()

	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusOK)
}

func (api *ApiConfig) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok {
		respondWithError(w, http.StatusInternalServerError, "Erro interno: usuário não identificado no contexto")
		return
	}

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID de usuário inválido")
		return
	}

	user, err := api.DB.GetUserByID(r.Context(), userUUID)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "Usuário não encontrado")
		return
	}

	w.WriteHeader(http.StatusOK)

	res := userRes{
		ID:         user.ID.String(),
		Username:   user.Username,
		Email:      user.Email,
		GlobalRole: user.GlobalRole,
	}

	_ = json.NewEncoder(w).Encode(res)
}
