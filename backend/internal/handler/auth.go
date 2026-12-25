package handler

import (
	"backend/internal/database"
	"backend/internal/middleware"
	"backend/internal/rbac"
	"backend/internal/utils"
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/lib/pq"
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

func (api *ApiConfig) SeedUsers() {
	hashedPass, err := bcrypt.GenerateFromPassword([]byte("admin"), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("failed to generate bcrypt from password.")
		return
	}

	params := database.SeedUserParams{
		Username:     "admin",
		Email:        "admin@admin.com",
		PasswordHash: string(hashedPass),
		GlobalRole:   rbac.GlobalRoleNiteAdmin,
	}

	ctx := context.Background()

	err = api.DB.SeedUser(ctx, params)
	if err != nil {
		log.Printf("failed to seed user: %v.", err)
		return
	}
}

func (api *ApiConfig) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req userReq

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Password) < 6 || len(req.Password) > 24 {
		respondWithError(w, http.StatusBadRequest, "A senha deve ter entre 6 e 24 caracteres.")
		return
	}

	hashedPass, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Foi aqui")
		return
	}

	params := database.CreateUserParams{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: string(hashedPass),
		GlobalRole:   rbac.GlobalRoleGuest,
	}

	user, err := api.DB.CreateUser(r.Context(), params)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == "23505" {
				respondWithError(w, http.StatusConflict, "Este nome de usuário ou e-mail já está em uso.")
				return
			}
		}
		log.Printf("ERRO REAL DO POSTGRES: %v\n", err)
		respondWithError(w, http.StatusInternalServerError, "Não, Foi aqui")
		return
	}

	token, err := api.Sessions.Create(r.Context(), user.ID)
	if err != nil {
		log.Printf("failed to create session: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar autenticação.")
		return
	}

	cookie := utils.GenerateAuthCookie(token)
	http.SetCookie(w, cookie)

	w.WriteHeader(http.StatusCreated)

	res := userRes{
		ID:         user.ID.String(),
		Username:   user.Username,
		Email:      user.Email,
		GlobalRole: user.GlobalRole,
	}

	_ = json.NewEncoder(w).Encode(res)
}

func (api *ApiConfig) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req userReq

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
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

	if user.DeactivatedAt.Valid {
		respondWithError(w, http.StatusForbidden, "Esta conta está desativada.")
		return
	}

	token, err := api.Sessions.Create(r.Context(), user.ID)
	if err != nil {
		log.Printf("failed to create session: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Erro ao gerar autenticação.")
		return
	}

	cookie := utils.GenerateAuthCookie(token)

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
