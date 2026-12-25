package main

import (
	"backend/env"
	"backend/internal/database"
	"backend/internal/github"
	"backend/internal/handler"
	"backend/internal/middleware"
	"backend/internal/session"
	"context"
	"log"
	"net/http"
)

func main() {
	env.Load()

	db := database.Connect()
	defer func() { _ = db.Close() }()

	if err := database.Migrate(context.Background(), db); err != nil {
		log.Fatal("Error applying migrations: ", err)
	}

	queries := database.New(db)

	api := handler.ApiConfig{
		DB:       queries,
		SqlDB:    db,
		Sessions: session.NewStore(queries),
		Issues:   github.NewService(),
		Limits:   handler.NewLimits(),
	}

	api.SeedAdmin()

	requireAuth := middleware.NewAuthMiddleware(api.Sessions)

	router := http.NewServeMux()

	router.HandleFunc("POST /auth/register", api.Register)
	router.HandleFunc("POST /auth/login", api.Login)
	router.HandleFunc("POST /auth/logout", api.Logout)
	router.HandleFunc("GET /auth/me", requireAuth(api.GetMe))

	router.HandleFunc("GET /auth/invitations/{token}", api.GetInvitation)

	router.HandleFunc("GET /admin/registrations", requireAuth(api.RequireAdmin(api.ListRegistrations)))
	router.HandleFunc("POST /admin/registrations/{id}/approve", requireAuth(api.RequireAdmin(api.ApproveRegistration)))
	router.HandleFunc("DELETE /admin/registrations/{id}", requireAuth(api.RequireAdmin(api.RejectRegistration)))
	router.HandleFunc("GET /admin/users", requireAuth(api.RequireAdmin(api.ListAccounts)))
	router.HandleFunc("PUT /admin/users/{id}/role", requireAuth(api.RequireAdmin(api.UpdateGlobalRole)))
	router.HandleFunc("POST /admin/users/{id}/deactivate", requireAuth(api.RequireAdmin(api.DeactivateAccount)))
	router.HandleFunc("POST /admin/users/{id}/reactivate", requireAuth(api.RequireAdmin(api.ReactivateAccount)))
	router.HandleFunc("GET /admin/invitations", requireAuth(api.RequireAdmin(api.ListInvitations)))
	router.HandleFunc("POST /admin/invitations", requireAuth(api.RequireAdmin(api.CreateInvitation)))
	router.HandleFunc("DELETE /admin/invitations/{id}", requireAuth(api.RequireAdmin(api.RevokeInvitation)))

	router.HandleFunc("POST /projects", requireAuth(api.CreateProject))
	router.HandleFunc("GET /explore", requireAuth(api.GetExploreProjects))
	router.HandleFunc("GET /myprojects", requireAuth(api.GetMyProjects))
	router.HandleFunc("GET /projects/{id}", requireAuth(api.GetProjectByID))
	router.HandleFunc("PUT /projects/{id}/repository", requireAuth(api.UpdateProjectRepository))
	// router.HandleFunc("DELETE /projects/{id}", requireAuth(api.DeleteProject))

	router.HandleFunc("POST /projects/{project_id}/tasks", requireAuth(api.CreateTask))
	router.HandleFunc("GET /projects/{project_id}/tasks", requireAuth(api.ListProjectTasks))
	router.HandleFunc("PUT /projects/{project_id}/tasks/{task_id}", requireAuth(api.UpdateTask))
	router.HandleFunc("PUT /projects/{project_id}/tasks/{task_id}/status", requireAuth(api.UpdateTaskStatus))
	router.HandleFunc("DELETE /projects/{project_id}/tasks/{task_id}", requireAuth(api.DeleteTask))

	router.HandleFunc("/health", handler.HealthCheck)

	log.Fatal(http.ListenAndServe(":8080", middleware.EnableCORS(middleware.CheckOrigin(router))))
}
