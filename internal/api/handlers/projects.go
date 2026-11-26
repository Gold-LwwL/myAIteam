package handlers

import (
	"encoding/json"
	"net/http"

	"project-center/internal/model"
)

type createProjectRequest struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	RepositoryURL    string `json:"repository_url"`
	RepositoryPath   string `json:"repository_path"`
	WorkingDirectory string `json:"working_directory"`
}

type updateProjectRequest struct {
	Description      *string `json:"description"`
	RepositoryURL    *string `json:"repository_url"`
	RepositoryPath   *string `json:"repository_path"`
	WorkingDirectory *string `json:"working_directory"`
}

// CreateProject creates a new project.
func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req createProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	project, err := h.Services.Projects.Create(r.Context(), serviceCreateProjectInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, project)
}

// ListProjects returns all projects.
func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	projects, err := h.Services.Projects.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	limit, offset := pageParams(r)
	respondOK(w, paginate(projects, limit, offset))
}

// GetProject returns a project by id.
func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	project, err := h.Services.Projects.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, project)
}

// UpdateProject updates project fields.
func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req updateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	in := updateProjectInputFromRequest(req)
	project, err := h.Services.Projects.Update(r.Context(), idParam(r, "id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, project)
}

// DeleteProject deletes a project.
func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	if err := h.Services.Projects.Delete(r.Context(), idParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": "deleted"})
}

// CompleteProject marks a project completed.
func (h *Handler) CompleteProject(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	if err := h.Services.Projects.SetStatus(r.Context(), idParam(r, "id"), model.ProjectCompleted); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": string(model.ProjectCompleted)})
}

// GetProjectStatus returns the aggregated project status.
func (h *Handler) GetProjectStatus(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	summary, err := h.Services.Projects.Status(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, summary)
}

// GetProjectAgents returns the agents linked to a project.
func (h *Handler) GetProjectAgents(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	agents, err := h.Services.Projects.ListAgents(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, agents)
}

// GetProjectTasks returns the tasks of a project.
func (h *Handler) GetProjectTasks(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	tasks, err := h.Services.Tasks.ListByProject(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, tasks)
}

// GetProjectBugs returns the bugs of a project.
func (h *Handler) GetProjectBugs(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	bugs, err := h.Services.Bugs.List(r.Context(), ptr(idParam(r, "id")), "")
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bugs)
}

// GetProjectEvents returns the events of a project.
func (h *Handler) GetProjectEvents(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	projectID := idParam(r, "id")
	events, err := h.Services.Events.List(r.Context(), &projectID, "")
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, events)
}
