package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"project-center/internal/auth"
	"project-center/internal/api/dto"
	"project-center/internal/model"
	"project-center/internal/repository"
	"project-center/internal/service"
)

func ptr(s string) *string { return &s }

func serviceCreateProjectInput(req createProjectRequest) service.CreateProjectInput {
	return service.CreateProjectInput{
		Name:             req.Name,
		Description:      req.Description,
		RepositoryURL:    req.RepositoryURL,
		RepositoryPath:   req.RepositoryPath,
		WorkingDirectory: req.WorkingDirectory,
	}
}

func updateProjectInputFromRequest(req updateProjectRequest) service.UpdateProjectInput {
	in := service.UpdateProjectInput{}
	if req.Description != nil {
		in.Description = *req.Description
	}
	if req.RepositoryURL != nil {
		in.RepositoryURL = *req.RepositoryURL
	}
	if req.RepositoryPath != nil {
		in.RepositoryPath = *req.RepositoryPath
	}
	if req.WorkingDirectory != nil {
		in.WorkingDirectory = *req.WorkingDirectory
	}
	return in
}

func createTaskInputFromRequest(req createTaskRequest) service.CreateTaskInput {	in := service.CreateTaskInput{
		ProjectID:   req.ProjectID,
		Title:       req.Title,
		Description: req.Description,
		TaskType:    req.TaskType,
		Priority:    req.Priority,
		ParentTaskID: strPtr(req.ParentTaskID),
		Deadline:    parseDeadline(req.Deadline),
	}
	return in
}

func updateTaskInputFromRequest(req updateTaskRequest) service.UpdateTaskInput {
	in := service.UpdateTaskInput{
		Title:        req.Title,
		Description:  req.Description,
		TaskType:     req.TaskType,
		Priority:     req.Priority,
		ParentTaskID: strPtr(req.ParentTaskID),
		Deadline:     parseDeadline(req.Deadline),
	}
	return in
}

func createBugInputFromRequest(req createBugRequest) service.CreateBugInput {
	return service.CreateBugInput{
		ProjectID:         req.ProjectID,
		TaskID:            strPtr(req.TaskID),
		Title:             req.Title,
		Description:       req.Description,
		Severity:          req.Severity,
		Priority:          req.Priority,
		ReporterAgentID:   req.ReporterAgentID,
		AssignedAgentID:   req.AssignedAgentID,
		ReproductionSteps: req.ReproductionSteps,
		ExpectedResult:    req.ExpectedResult,
		ActualResult:      req.ActualResult,
		Environment:       req.Environment,
	}
}

func submitTestReportInputFromRequest(req submitTestReportRequest) service.SubmitTestReportInput {
	return service.SubmitTestReportInput{
		ProjectID:          req.ProjectID,
		TaskID:             strPtr(req.TaskID),
		TesterAgentID:      strPtr(req.TesterAgentID),
		TestType:           req.TestType,
		Status:             req.Status,
		Summary:            req.Summary,
		Environment:        req.Environment,
		CreateBugOnFailure: req.CreateBugOnFailure,
		BugTitle:           req.BugTitle,
		BugDescription:     req.BugDescription,
	}
}

func createExecutionInputFromRequest(req createExecutionRequest) service.CreateExecutionInput {
	return service.CreateExecutionInput{
		ProjectID:        req.ProjectID,
		TaskID:           strPtr(req.TaskID),
		AgentID:          req.AgentID,
		ExecutorType:     req.ExecutorType,
		Command:          req.Command,
		Args:             req.Args,
		Prompt:           req.Prompt,
		WorkingDirectory: req.WorkingDirectory,
		Env:              req.Env,
	}
}

func parseDeadline(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

type serviceRegisterAgentInput struct {
	Name          string
	Role          string
	Description   string
	RuntimeType   string
	Endpoint      string
	Capabilities  []string
}

func serviceRegisterAgentInputFromRequest(req createAgentRequest) service.RegisterAgentInput {
	return service.RegisterAgentInput{
		Name: req.Name, Role: req.Role, Description: req.Description,
		RuntimeType: req.RuntimeType, Endpoint: req.Endpoint, Capabilities: req.Capabilities,
	}
}

type serviceUpdateAgentInput struct {
	Name          *string
	Role          *string
	Description   *string
	RuntimeType   *string
	Endpoint      *string
	Capabilities  *[]string
	Status        string
}

func serviceUpdateAgentInputFromRequest(req updateAgentRequest) service.UpdateAgentInput {
	in := service.UpdateAgentInput{}
	if req.Name != nil {
		in.Name = *req.Name
	}
	if req.Role != nil {
		in.Role = *req.Role
	}
	if req.Description != nil {
		in.Description = *req.Description
	}
	if req.RuntimeType != nil {
		in.RuntimeType = *req.RuntimeType
	}
	if req.Endpoint != nil {
		in.Endpoint = *req.Endpoint
	}
	if req.Capabilities != nil {
		in.Capabilities = *req.Capabilities
	}
	if req.Status != nil && *req.Status != "" {
		in.Status = model.AgentStatus(*req.Status)
	}
	return in
}

func statusAgentStatus(s string) model.AgentStatus { return model.AgentStatus(s) }

func serviceSubmitTaskInput(req submitTaskRequest) service.SubmitResultInput {
	return service.SubmitResultInput{
		Summary: req.Summary, ChangedFiles: req.ChangedFiles, GitCommit: req.GitCommit,
		TestResults: req.TestResults, Artifacts: req.Artifacts, Notes: req.Notes,
	}
}

func serviceCreateRequirementInput(req createRequirementRequest) service.CreateRequirementInput {
	return service.CreateRequirementInput{
		ProjectID: req.ProjectID, Title: req.Title, Description: req.Description,
		Priority: req.Priority, Status: req.Status,
	}
}

func serviceUpdateRequirementInput(req updateRequirementRequest) service.UpdateRequirementInput {
	return service.UpdateRequirementInput{
		Title: req.Title, Description: req.Description, Status: req.Status, Priority: req.Priority,
	}
}

func serviceSubmitReviewInput(req submitReviewRequest) service.SubmitReviewInput {
	return service.SubmitReviewInput{
		ProjectID:       req.ProjectID,
		TaskID:          strPtr(req.TaskID),
		ReviewerAgentID: strPtr(req.ReviewerAgentID),
		CommitHash:      req.CommitHash,
		Status:          req.Status,
		Summary:         req.Summary,
		Findings:        req.Findings,
		Approved:        req.Approved,
	}
}

func serviceCreateTestPlanInput(req createTestPlanRequest) service.CreateTestPlanInput {
	return service.CreateTestPlanInput{
		ProjectID: req.ProjectID, TaskID: strPtr(req.TaskID), TesterAgentID: strPtr(req.TesterAgentID),
		TestType: req.TestType, Title: req.Title, Description: req.Description,
	}
}

func serviceUpdateBugInput(req updateBugRequest) service.UpdateBugInput {
	return service.UpdateBugInput{
		Title: req.Title, Description: req.Description, Severity: req.Severity,
		Priority: req.Priority, TaskID: req.TaskID, ReproductionSteps: req.ReproductionSteps,
		ExpectedResult: req.ExpectedResult, ActualResult: req.ActualResult, Environment: req.Environment,
	}
}

// Services bundles every business service used by the HTTP handlers.
type Services struct {
	Projects     *service.ProjectService
	Requirements *service.RequirementService
	Agents       *service.AgentService
	Roles        *service.RoleService
	Tasks        *service.TaskService
	Bugs       *service.BugService
	Messages   *service.MessageService
	Tests      *service.TestService
	Reviews    *service.ReviewService
	Artifacts  *service.ArtifactService
	Events     *service.EventService
	Executions *service.ExecutionService
	Scheduler  *service.SchedulerService
	System     *service.SystemService
	Tokens     *auth.TokenService
}

// Handler holds the service dependencies.
type Handler struct {
	Services *Services
}

func NewHandler(s *Services) *Handler { return &Handler{Services: s} }

// respondOK writes a 200 JSON response.
func respondOK(w http.ResponseWriter, body any) { dto.WriteJSON(w, http.StatusOK, body) }

// respondCreated writes a 201 JSON response.
func respondCreated(w http.ResponseWriter, body any) { dto.WriteJSON(w, http.StatusCreated, body) }

// validationError writes a 400 validation error.
func validationError(w http.ResponseWriter, msg string) {
	dto.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
}

// badRequest writes a 400 request error.
func badRequest(w http.ResponseWriter, msg string) {
	dto.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", msg)
}

// notFound writes a 404 error.
func notFound(w http.ResponseWriter) {
	dto.WriteError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
}

// writeError maps a service error onto the unified error response.
func writeError(w http.ResponseWriter, err error) {
	var txErr *service.TxError
	switch {
	case errors.Is(err, repository.ErrNotFound):
		dto.WriteError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.As(err, &txErr):
		dto.WriteError(w, http.StatusBadRequest, "ERROR", err.Error())
	default:
		dto.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}

// requirePerm checks the token holds the required permission, writing 403 on
// failure.
func requirePerm(r *http.Request, required string) bool {
	tk, ok := auth.TokenFromRequest(r)
	if !ok {
		return false
	}
	for _, p := range tk.Permissions {
		if p == required {
			return true
		}
	}
	return false
}

// permDenied writes a 403 for the missing permission.
func permDenied(w http.ResponseWriter, required string) {
	dto.WriteError(w, http.StatusForbidden, "FORBIDDEN", "missing permission "+required)
}

// idParam returns a chi route parameter.
func idParam(r *http.Request, key string) string {
	return r.PathValue(key)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// pageParams reads optional limit/offset query parameters. limit<=0 means
// "no limit"; values are clamped so a client cannot request unbounded pages.
func pageParams(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	limit, _ = strconv.Atoi(q.Get("limit"))
	offset, _ = strconv.Atoi(q.Get("offset"))
	if limit < 0 {
		limit = 0
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// paginate applies offset/limit to an in-memory slice.
func paginate[T any](items []T, limit, offset int) []T {
	if items == nil {
		items = []T{}
	}
	if offset >= len(items) {
		return []T{}
	}
	items = items[offset:]
	if limit > 0 && limit < len(items) {
		items = items[:limit]
	}
	return items
}

// queryStringPtr returns a pointer to a query parameter value, or nil when the
// parameter is absent.
func queryStringPtr(r *http.Request, key string) *string {
	v := r.URL.Query().Get(key)
	if v == "" {
		return nil
	}
	return &v
}

func serviceSendMessageInput(req sendMessageRequest) service.SendMessageInput {
	return service.SendMessageInput{
		ProjectID: req.ProjectID,
		SenderAgentID: req.SenderAgentID,
		ReceiverAgentID: req.ReceiverAgentID,
		TaskID: strPtr(req.TaskID),
		MessageType: req.MessageType,
		Content: req.Content,
	}
}
