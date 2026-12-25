package handler

import (
	"backend/env"
	"backend/internal/database"
	"backend/internal/rbac"
	"context"
	"database/sql"
	"errors"
	"log"

	"golang.org/x/crypto/bcrypt"
)

const minAdminPasswordLength = 8

// SeedAdmin creates the first admin from ADMIN_USERNAME, ADMIN_EMAIL and
// ADMIN_PASSWORD. Without them no admin is created: there are no default
// credentials. An account that already exists is never changed.
func (api *ApiConfig) SeedAdmin() {
	ctx := context.Background()

	api.lockDefaultAdmin(ctx)

	username := env.Get("ADMIN_USERNAME", "")
	email := env.Get("ADMIN_EMAIL", "")
	password := env.Get("ADMIN_PASSWORD", "")

	if username == "" && email == "" && password == "" {
		return
	}
	if username == "" || email == "" || len(password) < minAdminPasswordLength {
		log.Printf("Admin não criado: defina ADMIN_USERNAME, ADMIN_EMAIL e ADMIN_PASSWORD (mínimo de %d caracteres).", minAdminPasswordLength)
		return
	}

	hashedPass, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Admin não criado: %v", err)
		return
	}

	created, err := api.DB.SeedUser(ctx, database.SeedUserParams{
		Username:     username,
		Email:        email,
		PasswordHash: string(hashedPass),
		GlobalRole:   rbac.GlobalRoleNiteAdmin,
	})
	if err != nil {
		log.Printf("Admin não criado: %v", err)
		return
	}
	if created == 0 {
		log.Println("Admin não criado: ADMIN_USERNAME ou ADMIN_EMAIL já está em uso.")
	}
}

// lockDefaultAdmin disables the admin/admin login that earlier versions created
// at startup, which would otherwise stay valid in databases that already exist.
// The account keeps its data, and is left alone if its password was changed.
func (api *ApiConfig) lockDefaultAdmin(ctx context.Context) {
	user, err := api.DB.GetUserByUsername(ctx, "admin")
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		log.Printf("Erro ao verificar o admin padrão: %v", err)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("admin")) != nil {
		return
	}

	// "!" is not a valid bcrypt hash, so no password matches it.
	err = api.DB.UpdateUserPasswordHash(ctx, database.UpdateUserPasswordHashParams{
		ID:           user.ID,
		PasswordHash: "!",
	})
	if err != nil {
		log.Printf("Erro ao bloquear o admin padrão: %v", err)
		return
	}
	if err := api.DB.DeleteUserSessions(ctx, user.ID); err != nil {
		log.Printf("Erro ao encerrar as sessões do admin padrão: %v", err)
	}
	log.Println("O login padrão admin/admin foi bloqueado. Se não houver outro admin, defina ADMIN_USERNAME, ADMIN_EMAIL e ADMIN_PASSWORD.")
}
