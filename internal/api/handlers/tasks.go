package handlers

import (
	"encoding/json"
	"net/http"

	"project-center/internal/model"
)

type createTaskRequest struct {
	ProjectID    string `json:"project_id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	TaskType     string `json:"task_type"`
	Priority     string `json:"priority"`
	ParentTaskID string `json:"parent_task_id"`
	Deadline     string `json:"deadline"`
	CreatedBy    string `json:"created_by"`
}

type updateTaskRequest struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	TaskType     string `json:"task_type"`
	Priority     string `json:"priority"`
	ParentTaskID string `json:"parent_task_id"`
	Deadline     string `json:"deadline"`
}

type submitTaskRequest struct {
	Summary      string   `json:"summary"`
	ChangedFiles []string `json:"changed_files"`
	GitCommit    string   `json:"git_commit"`
	TestResults  []string `json:"test_results"`
	Artifacts    []string `json:"artifacts"`
	Notes        string   `json:"notes"`
}

type dependencyRequest struct {
	DependsOnTaskID string `json:"depends_on_task_id"`
}

type assignRequest struct {
	AgentID string `json:"agent_id"`
}

type claimRequest struct {
	AgentID string `json:"agent_id"`
}

type progressRequest struct {
	Percent int `json:"percent"`
}

// CreateTask creates a task.
func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_CREATE") {
		permDenied(w, "TASK_CREATE")
		return
	}
	var req createTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Create(r.Context(), createTaskInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, task)
}

// ListTasks returns tasks, optionally filtered by project.
func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	var tasks []model.Task
	var err error
	if projectID != "" {
		tasks, err = h.Services.Tasks.ListByProject(r.Context(), projectID)
	} else {
		tasks, err = h.Services.Tasks.ListAll(r.Context())
	}
	if err != nil {
		writeError(w, err)
		return
	}
	limit, offset := pageParams(r)
	respondOK(w, paginate(tasks, limit, offset))
}

// GetTask returns a task by id.
func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	task, err := h.Services.Tasks.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// UpdateTask updates task fields.
func (h *Handler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	var req updateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Update(r.Context(), idParam(r, "id"), updateTaskInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// AssignTask assigns an agent to a task.
func (h *Handler) AssignTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_ASSIGN") {
		permDenied(w, "TASK_ASSIGN")
		return
	}
	var req assignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Assign(r.Context(), idParam(r, "id"), req.AgentID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// ClaimTask lets an agent claim a pending task.
func (h *Handler) ClaimTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_ASSIGN") {
		permDenied(w, "TASK_ASSIGN")
		return
	}
	var req claimRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Claim(r.Context(), idParam(r, "id"), req.AgentID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// ReleaseTask releases an assigned task.
func (h *Handler) ReleaseTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	task, err := h.Services.Tasks.Release(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// StartTask starts an assigned task.
func (h *Handler) StartTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	task, err := h.Services.Tasks.Start(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// ProgressTask reports task progress.
func (h *Handler) ProgressTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	var req progressRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Progress(r.Context(), idParam(r, "id"), req.Percent)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// SubmitTask records a submission result.
func (h *Handler) SubmitTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	var req submitTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	task, err := h.Services.Tasks.Submit(r.Context(), idParam(r, "id"), serviceSubmitTaskInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// ApproveTask completes a task (review/test approved).
func (h *Handler) ApproveTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_APPROVE") {
		permDenied(w, "TASK_APPROVE")
		return
	}
	task, err := h.Services.Tasks.Complete(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// RejectTask sends a task back for rework.
func (h *Handler) RejectTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	task, err := h.Services.Tasks.Reject(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// CancelTask cancels a task.
func (h *Handler) CancelTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_UPDATE") {
		permDenied(w, "TASK_UPDATE")
		return
	}
	task, err := h.Services.Tasks.Cancel(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	// Cancelling a task must also stop any Agent process still running for it.
	if h.Services.Executions != nil {
		if _, cancelErr := h.Services.Executions.CancelActiveByTask(r.Context(), task.ID); cancelErr != nil {
			writeError(w, cancelErr)
			return
		}
	}
	respondOK(w, task)
}

// ExecuteTask records a task execution request and wakes the dispatcher. The
// HTTP request does not wait for the Agent CLI to finish.
func (h *Handler) ExecuteTask(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_CREATE") {
		permDenied(w, "EXECUTION_CREATE")
		return
	}
	task, err := h.Services.Tasks.SubmitForExecution(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, task)
}

// GetTaskDependencies returns the task dependencies of a task.
func (h *Handler) GetTaskDependencies(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	deps, err := h.Services.Tasks.ListDependencies(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, deps)
}

// AddTaskDependency adds a task dependency.
func (h *Handler) AddTaskDependency(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_CREATE") {
		permDenied(w, "TASK_CREATE")
		return
	}
	var req dependencyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	dep, err := h.Services.Tasks.AddDependency(r.Context(), idParam(r, "id"), req.DependsOnTaskID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, dep)
}

// GetTaskContext returns the full execution context for a task.
func (h *Handler) GetTaskContext(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	ctx, err := h.Services.Tasks.TaskContext(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, ctx)
}

// ListTaskExecutions returns the execution history of a task.
func (h *Handler) ListTaskExecutions(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	execs, err := h.Services.Tasks.ListTaskExecutions(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, execs)
}
