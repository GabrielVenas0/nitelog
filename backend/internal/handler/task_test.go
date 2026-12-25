package handler

import (
	"backend/internal/database"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func taskPath(project database.Project, task database.Task) string {
	return "/projects/" + project.ID.String() + "/tasks/" + task.ID.String()
}

func (f *fixture) storedTask(t *testing.T, project database.Project, task database.Task) database.Task {
	t.Helper()
	stored, err := f.api.DB.GetProjectTask(context.Background(), database.GetProjectTaskParams{ID: task.ID, ProjectID: project.ID})
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestUpdateTaskAccess(t *testing.T) {
	f := newFixture(t)

	tests := []struct {
		name    string
		user    uuid.UUID
		project database.Project
		want    int
	}{
		{"nite admin", f.niteAdmin, f.private, http.StatusOK},
		{"manager", f.manager, f.private, http.StatusOK},
		{"member who is not the creator", f.otherMember, f.private, http.StatusOK},
		{"project guest", f.projectGuest, f.private, http.StatusForbidden},
		{"left", f.left, f.private, http.StatusNotFound},
		{"manager of another project", f.outsider, f.private, http.StatusNotFound},
		{"unknown user", f.unknown, f.private, http.StatusNotFound},
		{"public, member", f.member, f.public, http.StatusOK},
		{"public, not a member", f.outsider, f.public, http.StatusForbidden},
		{"public, invited", f.invited, f.public, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := f.addTask(t, tt.project, uuid.NullUUID{UUID: f.member, Valid: true})
			path := taskPath(tt.project, task)

			expectStatus(t, f.do(tt.user, "PUT", path, `{"name":"renamed","description":"why"}`), tt.want)
			expectStatus(t, f.do(tt.user, "PUT", path+"/status", `{"status":"Concluído"}`), tt.want)

			got := f.storedTask(t, tt.project, task)
			wantName, wantDescription, wantStatus := "task", "", "Não iniciado"
			if tt.want == http.StatusOK {
				wantName, wantDescription, wantStatus = "renamed", "why", "Concluído"
			}
			if got.Name != wantName || got.Description != wantDescription || got.Status != wantStatus {
				t.Errorf("stored task = %+v", got)
			}
		})
	}
}

// A user must not reach a task by naming a project where they have rights.
func TestUpdateTaskThroughAnotherProject(t *testing.T) {
	f := newFixture(t)
	task := f.addTask(t, f.private, uuid.NullUUID{UUID: f.member, Valid: true})
	path := taskPath(f.other, task)

	expectStatus(t, f.do(f.outsider, "PUT", path, `{"name":"renamed"}`), http.StatusNotFound)
	expectStatus(t, f.do(f.outsider, "PUT", path+"/status", `{"status":"Concluído"}`), http.StatusNotFound)
	if got := f.storedTask(t, f.private, task); got.Name != "task" || got.Status != "Não iniciado" {
		t.Errorf("stored task = %+v", got)
	}
}

func TestTaskFieldLimits(t *testing.T) {
	f := newFixture(t)
	f.api.Issues = &fakeIssues{}
	task := f.addTask(t, f.private, uuid.NullUUID{UUID: f.member, Valid: true})

	tests := []struct {
		name, taskName, description string
		ok                          bool
	}{
		{"100 characters with accents", strings.Repeat("ã", 100), "", true},
		{"101 characters", strings.Repeat("a", 101), "", false},
		{"3 characters", "abc", "", true},
		{"2 characters", "ãã", "", false},
		{"only spaces", "     ", "", false},
		{"longest description", "task", strings.Repeat("ã", 5000), true},
		{"description too long", "task", strings.Repeat("a", 5001), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(taskReq{Name: tt.taskName, Description: tt.description})
			wantCreate, wantUpdate := http.StatusCreated, http.StatusOK
			if !tt.ok {
				wantCreate, wantUpdate = http.StatusBadRequest, http.StatusBadRequest
			}

			created := f.do(f.member, "POST", "/projects/"+f.private.ID.String()+"/tasks", string(body))
			expectStatus(t, created, wantCreate)
			expectStatus(t, f.do(f.member, "PUT", taskPath(f.private, task), string(body)), wantUpdate)

			if tt.ok {
				var got database.Task
				if err := json.Unmarshal(created.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got.Name != tt.taskName || got.Description != tt.description || got.Status != "Não iniciado" {
					t.Errorf("created task = %+v", got)
				}
			}
		})
	}
}

func TestUpdateTaskStatusValues(t *testing.T) {
	f := newFixture(t)
	task := f.addTask(t, f.private, uuid.NullUUID{UUID: f.member, Valid: true})
	path := taskPath(f.private, task) + "/status"

	// The database accepts every status the API does.
	for _, status := range taskStatuses {
		expectStatus(t, f.do(f.member, "PUT", path, `{"status":"`+status+`"}`), http.StatusOK)
		if got := f.storedTask(t, f.private, task).Status; got != status {
			t.Errorf("status = %q, want %q", got, status)
		}
	}
	expectStatus(t, f.do(f.member, "PUT", path, `{"status":"Feito"}`), http.StatusBadRequest)
	expectStatus(t, f.do(f.member, "PUT", path, `{}`), http.StatusBadRequest)
}
