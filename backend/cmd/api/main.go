package main

import (
	"backend/env"
	"backend/internal/database"
	"backend/internal/github"
	"backend/internal/handler"
	"backend/internal/middleware"
	"log"
	"net/http"
)

func main() {
	env.Load()

	db := database.Connect()
	defer func() { _ = db.Close() }()
	queries := database.New(db)

	api := handler.ApiConfig{
		DB:     queries,
		SqlDB:  db,
		Issues: github.NewService(),
	}

	api.SeedUsers()

	router := http.NewServeMux()

	router.HandleFunc("POST /auth/register", api.Register)
	router.HandleFunc("POST /auth/login", api.Login)
	router.HandleFunc("POST /auth/logout", middleware.AuthMiddleware(handler.Logout))
	router.HandleFunc("GET /auth/me", middleware.AuthMiddleware(api.GetMe))

	router.HandleFunc("POST /projects", middleware.AuthMiddleware(api.CreateProject))
	router.HandleFunc("GET /explore", middleware.AuthMiddleware(api.GetExploreProjects))
	router.HandleFunc("GET /myprojects", middleware.AuthMiddleware(api.GetMyProjects))
	router.HandleFunc("GET /projects/{id}", middleware.AuthMiddleware(api.GetProjectByID))
	router.HandleFunc("PUT /projects/{id}/repository", middleware.AuthMiddleware(api.UpdateProjectRepository))
	// router.HandleFunc("DELETE /projects/{id}",AuthMiddleware(handler.DeleteProject))

	router.HandleFunc("POST /projects/{project_id}/tasks", middleware.AuthMiddleware(api.CreateTask))
	router.HandleFunc("GET /projects/{project_id}/tasks", middleware.AuthMiddleware(api.ListProjectTasks))
	router.HandleFunc("DELETE /projects/{project_id}/tasks/{task_id}", middleware.AuthMiddleware(api.DeleteTask))

	router.HandleFunc("/health", handler.HealthCheck)

	log.Fatal(http.ListenAndServe(":8080", middleware.EnableCORS(router)))
}
