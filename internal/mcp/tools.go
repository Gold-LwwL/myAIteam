package mcp

import (
	"context"
	"fmt"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"project-center/internal/auth"
	"project-center/internal/model"
	"project-center/internal/service"
)

// ---- shared output wrappers -------------------------------------------------

type projectsOut struct {
	Projects []model.Project `json:"projects"`
}

type agentsOut struct {
	Agents []model.Agent `json:"agents"`
}

type tasksOut struct {
	Tasks []model.Task `json:"tasks"`
}

type dependenciesOut struct {
	Dependencies []model.Dependency `json:"dependencies"`
}

type bugsOut struct {
	Bugs []model.Bug `json:"bugs"`
}

type messagesOut struct {
	Messages []model.Message `json:"messages"`
}

type eventsOut struct {
	Events []model.Event `json:"events"`
}

type testPlansOut struct {
	Plans []model.TestPlan `json:"plans"`
}

type testReportsOut struct {
	Reports []model.TestReport `json:"reports"`
}

type statusOut struct {
	Status string `json:"status"`
}

// principal returns the authenticated caller derived from the MCP request
// context. Tools must never trust an agent_id supplied by the client.
func (s *Server) principal(ctx context.Context) (*auth.Principal, error) {
	p := auth.PrincipalFromContext(ctx)
	if p == nil {
		return nil, fmt.Errorf("mcp request is not authenticated")
	}
	return p, nil
}

// resolveAgentID returns the acting agent. Agent tokens can only act as
// themselves; an admin token may explicitly act on behalf of an agent (used by
// the PM/admin workflow and tests). Client-supplied IDs from agent tokens are
// ignored.
func resolveAgentID(p *auth.Principal, override string) (string, error) {
	if p.IsAdmin() {
		if override == "" {
			return "", fmt.Errorf("agent_id is required when acting as an administrator")
		}
		return override, nil
	}
	if p.IsAgent() {
		return p.AgentID, nil
	}
	return "", fmt.Errorf("this tool requires an agent token")
}

// requirePMOrAdmin enforces management operations on PM agents or admin tokens.
func requirePMOrAdmin(p *auth.Principal) error {
	if p.IsAdmin() || p.IsPM() {
		return nil
	}
	return fmt.Errorf("operation requires PM or administrator permission")
}

func agentPtr(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// ---- registration ----------------------------------------------------------

func (s *Server) registerTools() {
	// Project
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "create_project", Description: "创建一个项目"}, s.toolCreateProject)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_project", Description: "查询一个项目"}, s.toolGetProject)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "list_projects", Description: "列出所有项目"}, s.toolListProjects)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_project_status", Description: "查询项目状态汇总"}, s.toolGetProjectStatus)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "create_requirement", Description: "创建需求"}, s.toolCreateRequirement)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_requirement", Description: "查询需求"}, s.toolGetRequirement)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "list_requirements", Description: "查询项目需求列表"}, s.toolListRequirements)

	// Agent
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "register_agent", Description: "注册一个 Agent"}, s.toolRegisterAgent)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "agent_heartbeat", Description: "Agent 心跳"}, s.toolAgentHeartbeat)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_agent_info", Description: "查询 Agent 信息"}, s.toolGetAgentInfo)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_my_tasks", Description: "查询当前 Agent 的待办任务"}, s.toolGetMyTasks)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_my_messages", Description: "查询当前 Agent 的消息"}, s.toolGetMyMessages)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "send_message", Description: "以当前 Agent 身份发送消息"}, s.toolSendMessage)

	// Task
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "create_task", Description: "创建任务"}, s.toolCreateTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "assign_task", Description: "分配任务给 Agent"}, s.toolAssignTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "claim_task", Description: "领取任务"}, s.toolClaimTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "release_task", Description: "释放任务"}, s.toolReleaseTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "start_task", Description: "开始任务"}, s.toolStartTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "report_progress", Description: "汇报任务进度"}, s.toolReportProgress)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "submit_result", Description: "提交任务结果（不等于完成）"}, s.toolSubmitResult)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "request_task_execution", Description: "请求自动执行任务（异步）"}, s.toolRequestTaskExecution)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "cancel_task_execution", Description: "取消任务及其运行中的执行"}, s.toolCancelTaskExecution)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_task", Description: "查询任务"}, s.toolGetTask)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "list_tasks", Description: "查询任务列表"}, s.toolListTasks)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_task_context", Description: "获取任务完整执行上下文"}, s.toolGetTaskContext)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "list_task_executions", Description: "查询任务执行历史"}, s.toolListTaskExecutions)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_task_dependencies", Description: "查询任务依赖"}, s.toolGetTaskDependencies)

	// Bug
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "create_bug", Description: "创建 Bug"}, s.toolCreateBug)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_bug", Description: "查询 Bug"}, s.toolGetBug)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "list_bugs", Description: "查询 Bug 列表"}, s.toolListBugs)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "assign_bug", Description: "分配 Bug"}, s.toolAssignBug)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "report_bug_fixed", Description: "标记 Bug 已修复"}, s.toolReportBugFixed)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "reopen_bug", Description: "重新打开 Bug"}, s.toolReopenBug)

	// Test
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "create_test_plan", Description: "创建测试计划"}, s.toolCreateTestPlan)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "submit_test_report", Description: "提交测试报告"}, s.toolSubmitTestReport)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_test_report", Description: "查询测试报告"}, s.toolGetTestReport)

	// Review
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "submit_review", Description: "提交代码审查结果"}, s.toolSubmitReview)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_review", Description: "查询代码审查"}, s.toolGetReview)

	// Event
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_project_events", Description: "查询项目事件"}, s.toolGetProjectEvents)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "get_pending_events", Description: "查询未处理事件"}, s.toolGetPendingEvents)
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{Name: "ack_event", Description: "确认事件"}, s.toolAckEvent)
}

// ---- project ----------------------------------------------------------------

type createProjectInput struct {
	Name        string `json:"name" jsonschema:"项目名称"`
	Description string `json:"description,omitempty" jsonschema:"项目描述"`
}

func (s *Server) toolCreateProject(ctx context.Context, _ *sdkmcp.CallToolRequest, in createProjectInput) (*sdkmcp.CallToolResult, model.Project, error) {
	project, err := s.services.Projects.Create(ctx, service.CreateProjectInput{Name: in.Name, Description: in.Description})
	if err != nil {
		s.logError("create_project", err)
		return nil, model.Project{}, err
	}
	return nil, *project, nil
}

type idInput struct {
	ID string `json:"id" jsonschema:"实体 ID"`
}

func (s *Server) toolGetProject(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Project, error) {
	project, err := s.services.Projects.Get(ctx, in.ID)
	if err != nil {
		s.logError("get_project", err)
		return nil, model.Project{}, err
	}
	return nil, *project, nil
}

type emptyInput struct{}

func (s *Server) toolListProjects(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, projectsOut, error) {
	projects, err := s.services.Projects.List(ctx)
	if err != nil {
		s.logError("list_projects", err)
		return nil, projectsOut{}, err
	}
	return nil, projectsOut{Projects: projects}, nil
}

func (s *Server) toolGetProjectStatus(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, statusOut, error) {
	summary, err := s.services.Projects.Status(ctx, in.ID)
	if err != nil {
		s.logError("get_project_status", err)
		return nil, statusOut{}, err
	}
	return nil, statusOut{Status: string(summary.Project.Status)}, nil
}

// ---- requirements ------------------------------------------------------------

type createRequirementInput struct {
	ProjectID   string `json:"project_id" jsonschema:"项目 ID"`
	Title       string `json:"title" jsonschema:"需求标题"`
	Description string `json:"description,omitempty" jsonschema:"需求描述"`
	Priority    string `json:"priority,omitempty" jsonschema:"优先级 low/normal/high/critical"`
	Status      string `json:"status,omitempty" jsonschema:"draft/open/in_progress/done/cancelled"`
}

type requirementsOut struct {
	Requirements []model.Requirement `json:"requirements"`
}

func (s *Server) toolCreateRequirement(ctx context.Context, _ *sdkmcp.CallToolRequest, in createRequirementInput) (*sdkmcp.CallToolResult, model.Requirement, error) {
	req, err := s.services.Requirements.Create(ctx, service.CreateRequirementInput{
		ProjectID: in.ProjectID, Title: in.Title, Description: in.Description,
		Priority: in.Priority, Status: in.Status,
	})
	if err != nil {
		s.logError("create_requirement", err)
		return nil, model.Requirement{}, err
	}
	return nil, *req, nil
}

func (s *Server) toolGetRequirement(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Requirement, error) {
	req, err := s.services.Requirements.Get(ctx, in.ID)
	if err != nil {
		s.logError("get_requirement", err)
		return nil, model.Requirement{}, err
	}
	return nil, *req, nil
}

func (s *Server) toolListRequirements(ctx context.Context, _ *sdkmcp.CallToolRequest, in projectEventsInput) (*sdkmcp.CallToolResult, requirementsOut, error) {
	reqs, err := s.services.Requirements.ListByProject(ctx, in.ProjectID)
	if err != nil {
		s.logError("list_requirements", err)
		return nil, requirementsOut{}, err
	}
	return nil, requirementsOut{Requirements: reqs}, nil
}

// ---- agent ------------------------------------------------------------------

type registerAgentInput struct {
	Name         string   `json:"name" jsonschema:"Agent 名称"`
	Role         string   `json:"role" jsonschema:"角色 PM/BA/SA/DEV/CODE_REVIEW/WHITEBOX/BLACKBOX/QA/RELEASE"`
	Description  string   `json:"description,omitempty" jsonschema:"描述"`
	RuntimeType  string   `json:"runtime_type,omitempty" jsonschema:"运行环境类型"`
	Endpoint     string   `json:"endpoint,omitempty" jsonschema:"接入端点"`
	Capabilities []string `json:"capabilities,omitempty" jsonschema:"能力列表"`
}

func (s *Server) toolRegisterAgent(ctx context.Context, _ *sdkmcp.CallToolRequest, in registerAgentInput) (*sdkmcp.CallToolResult, model.Agent, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Agent{}, err
	}
	if err := requirePMOrAdmin(p); err != nil {
		return nil, model.Agent{}, err
	}
	agent, err := s.services.Agents.Create(ctx, service.RegisterAgentInput{
		Name: in.Name, Role: in.Role, Description: in.Description,
		RuntimeType: in.RuntimeType, Endpoint: in.Endpoint, Capabilities: in.Capabilities,
	})
	if err != nil {
		s.logError("register_agent", err)
		return nil, model.Agent{}, err
	}
	return nil, *agent, nil
}

func (s *Server) toolAgentHeartbeat(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, statusOut, error) {
	p, err := s.principal(ctx)
	if err != nil || !p.IsAgent() {
		return nil, statusOut{}, fmt.Errorf("agent_heartbeat requires an agent token")
	}
	if err := s.services.Agents.Heartbeat(ctx, p.AgentID); err != nil {
		s.logError("agent_heartbeat", err)
		return nil, statusOut{}, err
	}
	return nil, statusOut{Status: "heartbeat_received"}, nil
}

func (s *Server) toolGetAgentInfo(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, model.Agent, error) {
	p, err := s.principal(ctx)
	if err != nil || !p.IsAgent() {
		return nil, model.Agent{}, fmt.Errorf("get_agent_info requires an agent token")
	}
	agent, err := s.services.Agents.Get(ctx, p.AgentID)
	if err != nil {
		s.logError("get_agent_info", err)
		return nil, model.Agent{}, err
	}
	return nil, *agent, nil
}

func (s *Server) toolGetMyTasks(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, tasksOut, error) {
	p, err := s.principal(ctx)
	if err != nil || !p.IsAgent() {
		return nil, tasksOut{}, fmt.Errorf("get_my_tasks requires an agent token")
	}
	tasks, err := s.services.Tasks.ListByAgent(ctx, p.AgentID)
	if err != nil {
		s.logError("get_my_tasks", err)
		return nil, tasksOut{}, err
	}
	return nil, tasksOut{Tasks: tasks}, nil
}

func (s *Server) toolGetMyMessages(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, messagesOut, error) {
	p, err := s.principal(ctx)
	if err != nil || !p.IsAgent() {
		return nil, messagesOut{}, fmt.Errorf("get_my_messages requires an agent token")
	}
	agentID := p.AgentID
	msgs, err := s.services.Messages.List(ctx, nil, &agentID, nil)
	if err != nil {
		s.logError("get_my_messages", err)
		return nil, messagesOut{}, err
	}
	return nil, messagesOut{Messages: msgs}, nil
}

type sendMessageInput struct {
	ReceiverAgentID string `json:"receiver_agent_id" jsonschema:"接收方 Agent ID"`
	TaskID          string `json:"task_id,omitempty" jsonschema:"关联任务 ID"`
	ProjectID       string `json:"project_id,omitempty" jsonschema:"项目 ID（可选，默认从任务或 Token 推导）"`
	MessageType     string `json:"message_type" jsonschema:"消息类型 QUESTION/ANSWER/..."`
	Content         string `json:"content" jsonschema:"消息内容"`
}

func (s *Server) toolSendMessage(ctx context.Context, _ *sdkmcp.CallToolRequest, in sendMessageInput) (*sdkmcp.CallToolResult, model.Message, error) {
	p, err := s.principal(ctx)
	if err != nil || !p.IsAgent() {
		return nil, model.Message{}, fmt.Errorf("send_message requires an agent token")
	}
	projectID := in.ProjectID
	var taskID *string
	if in.TaskID != "" {
		task, err := s.services.Tasks.Get(ctx, in.TaskID)
		if err != nil {
			s.logError("send_message", err)
			return nil, model.Message{}, err
		}
		projectID = task.ProjectID
		taskID = &in.TaskID
	}
	if projectID == "" {
		projectID = p.ProjectID
	}
	if projectID == "" {
		return nil, model.Message{}, fmt.Errorf("project_id could not be determined; provide task_id or project_id")
	}
	msg, err := s.services.Messages.Send(ctx, service.SendMessageInput{
		ProjectID: projectID, SenderAgentID: p.AgentID, ReceiverAgentID: in.ReceiverAgentID,
		TaskID: taskID, MessageType: in.MessageType, Content: in.Content,
	})
	if err != nil {
		s.logError("send_message", err)
		return nil, model.Message{}, err
	}
	return nil, *msg, nil
}

// ---- task -------------------------------------------------------------------

type createTaskInput struct {
	ProjectID          string `json:"project_id" jsonschema:"所属项目 ID"`
	Title              string `json:"title" jsonschema:"任务标题"`
	Description        string `json:"description,omitempty" jsonschema:"任务描述"`
	AcceptanceCriteria string `json:"acceptance_criteria,omitempty" jsonschema:"验收标准"`
	TaskType           string `json:"task_type" jsonschema:"任务类型 DEVELOPMENT/REQUIREMENT/..."`
	Priority           string `json:"priority,omitempty" jsonschema:"优先级 low/normal/high/critical"`
}

func (s *Server) toolCreateTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in createTaskInput) (*sdkmcp.CallToolResult, model.Task, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Task{}, err
	}
	if err := requirePMOrAdmin(p); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Create(ctx, service.CreateTaskInput{
		ProjectID: in.ProjectID, Title: in.Title, Description: in.Description,
		TaskType: in.TaskType, Priority: in.Priority, AcceptanceCriteria: in.AcceptanceCriteria,
		CreatedBy: agentPtr(p.AgentID),
	})
	if err != nil {
		s.logError("create_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

type taskAgentInput struct {
	TaskID  string `json:"task_id" jsonschema:"任务 ID"`
	AgentID string `json:"agent_id,omitempty" jsonschema:"Agent ID（仅管理员 Token 可指定；Agent Token 忽略此字段）"`
}

func (s *Server) toolAssignTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in taskAgentInput) (*sdkmcp.CallToolResult, model.Task, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Task{}, err
	}
	if err := requirePMOrAdmin(p); err != nil {
		return nil, model.Task{}, err
	}
	assignee := in.AgentID
	if assignee == "" && p.IsPM() {
		assignee = p.AgentID
	}
	if assignee == "" {
		return nil, model.Task{}, fmt.Errorf("agent_id is required to assign a task")
	}
	task, err := s.services.Tasks.Assign(ctx, in.TaskID, assignee)
	if err != nil {
		s.logError("assign_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

func (s *Server) toolClaimTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in taskAgentInput) (*sdkmcp.CallToolResult, model.Task, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Task{}, err
	}
	agentID, err := resolveAgentID(p, in.AgentID)
	if err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Claim(ctx, in.TaskID, agentID)
	if err != nil {
		s.logError("claim_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

func (s *Server) toolReleaseTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Task, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Release(ctx, in.ID)
	if err != nil {
		s.logError("release_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

func (s *Server) toolStartTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Task, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Start(ctx, in.ID)
	if err != nil {
		s.logError("start_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

type progressInput struct {
	TaskID  string `json:"task_id" jsonschema:"任务 ID"`
	Percent int    `json:"percent" jsonschema:"进度百分比 0-100"`
}

func (s *Server) toolReportProgress(ctx context.Context, _ *sdkmcp.CallToolRequest, in progressInput) (*sdkmcp.CallToolResult, model.Task, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Progress(ctx, in.TaskID, in.Percent)
	if err != nil {
		s.logError("report_progress", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

type submitResultInput struct {
	TaskID       string   `json:"task_id" jsonschema:"任务 ID"`
	Summary      string   `json:"summary" jsonschema:"结果摘要"`
	ChangedFiles []string `json:"changed_files,omitempty" jsonschema:"变更文件"`
	GitCommit    string   `json:"git_commit,omitempty" jsonschema:"Git commit"`
	TestResults  []string `json:"test_results,omitempty" jsonschema:"测试结果"`
	Artifacts    []string `json:"artifacts,omitempty" jsonschema:"产物"`
	Notes        string   `json:"notes,omitempty" jsonschema:"备注"`
}

func (s *Server) toolSubmitResult(ctx context.Context, _ *sdkmcp.CallToolRequest, in submitResultInput) (*sdkmcp.CallToolResult, model.Task, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, model.Task{}, err
	}
	result := service.SubmitResultInput{
		Summary: in.Summary, ChangedFiles: in.ChangedFiles, GitCommit: in.GitCommit,
		TestResults: in.TestResults, Artifacts: in.Artifacts, Notes: in.Notes,
	}
	task, err := s.services.Tasks.Submit(ctx, in.TaskID, result)
	if err != nil {
		s.logError("submit_result", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

func (s *Server) toolGetTask(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Task, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Get(ctx, in.ID)
	if err != nil {
		s.logError("get_task", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

type listTasksInput struct {
	ProjectID string `json:"project_id,omitempty" jsonschema:"可选项目 ID"`
}

func (s *Server) toolListTasks(ctx context.Context, _ *sdkmcp.CallToolRequest, in listTasksInput) (*sdkmcp.CallToolResult, tasksOut, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, tasksOut{}, err
	}
	var tasks []model.Task
	if p.IsAgent() && !p.IsPM() {
		all, listErr := s.services.Tasks.ListByAgent(ctx, p.AgentID)
		if listErr != nil {
			s.logError("list_tasks", listErr)
			return nil, tasksOut{}, listErr
		}
		for _, task := range all {
			if in.ProjectID == "" || task.ProjectID == in.ProjectID {
				tasks = append(tasks, task)
			}
		}
	} else if in.ProjectID == "" {
		tasks, err = s.services.Tasks.ListAll(ctx)
	} else {
		tasks, err = s.services.Tasks.ListByProject(ctx, in.ProjectID)
	}
	if err != nil {
		s.logError("list_tasks", err)
		return nil, tasksOut{}, err
	}
	return nil, tasksOut{Tasks: tasks}, nil
}

func (s *Server) toolGetTaskDependencies(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, dependenciesOut, error) {
	deps, err := s.services.Tasks.ListDependencies(ctx, in.ID)
	if err != nil {
		s.logError("get_task_dependencies", err)
		return nil, dependenciesOut{}, err
	}
	return nil, dependenciesOut{Dependencies: deps}, nil
}

// ---- bug --------------------------------------------------------------------

type createBugInput struct {
	ProjectID string `json:"project_id" jsonschema:"所属项目 ID"`
	Title     string `json:"title" jsonschema:"Bug 标题"`
	Severity  string `json:"severity" jsonschema:"严重程度 blocker/critical/major/minor/trivial"`
	Priority  string `json:"priority,omitempty" jsonschema:"优先级"`
}

func (s *Server) toolCreateBug(ctx context.Context, _ *sdkmcp.CallToolRequest, in createBugInput) (*sdkmcp.CallToolResult, model.Bug, error) {
	bug, err := s.services.Bugs.Create(ctx, service.CreateBugInput{
		ProjectID: in.ProjectID, Title: in.Title, Severity: in.Severity, Priority: in.Priority,
	})
	if err != nil {
		s.logError("create_bug", err)
		return nil, model.Bug{}, err
	}
	return nil, *bug, nil
}

func (s *Server) toolGetBug(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Bug, error) {
	bug, err := s.services.Bugs.Get(ctx, in.ID)
	if err != nil {
		s.logError("get_bug", err)
		return nil, model.Bug{}, err
	}
	return nil, *bug, nil
}

type listBugsInput struct {
	ProjectID string `json:"project_id,omitempty" jsonschema:"可选项目 ID"`
	Status    string `json:"status,omitempty" jsonschema:"可选状态"`
}

func (s *Server) toolListBugs(ctx context.Context, _ *sdkmcp.CallToolRequest, in listBugsInput) (*sdkmcp.CallToolResult, bugsOut, error) {
	var projectPtr *string
	if in.ProjectID != "" {
		projectPtr = &in.ProjectID
	}
	bugs, err := s.services.Bugs.List(ctx, projectPtr, in.Status)
	if err != nil {
		s.logError("list_bugs", err)
		return nil, bugsOut{}, err
	}
	return nil, bugsOut{Bugs: bugs}, nil
}

type bugAgentInput struct {
	BugID   string `json:"bug_id" jsonschema:"Bug ID"`
	AgentID string `json:"agent_id" jsonschema:"Agent ID"`
}

func (s *Server) toolAssignBug(ctx context.Context, _ *sdkmcp.CallToolRequest, in bugAgentInput) (*sdkmcp.CallToolResult, model.Bug, error) {
	bug, err := s.services.Bugs.Assign(ctx, in.BugID, in.AgentID)
	if err != nil {
		s.logError("assign_bug", err)
		return nil, model.Bug{}, err
	}
	return nil, *bug, nil
}

func (s *Server) toolReportBugFixed(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Bug, error) {
	bug, err := s.services.Bugs.Fix(ctx, in.ID)
	if err != nil {
		s.logError("report_bug_fixed", err)
		return nil, model.Bug{}, err
	}
	return nil, *bug, nil
}

func (s *Server) toolReopenBug(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Bug, error) {
	bug, err := s.services.Bugs.Reopen(ctx, in.ID)
	if err != nil {
		s.logError("reopen_bug", err)
		return nil, model.Bug{}, err
	}
	return nil, *bug, nil
}

// ---- test -------------------------------------------------------------------

type createTestPlanInput struct {
	ProjectID string `json:"project_id" jsonschema:"项目 ID"`
	TestType  string `json:"test_type" jsonschema:"UNIT/INTEGRATION/WHITEBOX/BLACKBOX/REGRESSION/ACCEPTANCE"`
	Title     string `json:"title,omitempty" jsonschema:"测试计划标题"`
}

func (s *Server) toolCreateTestPlan(ctx context.Context, _ *sdkmcp.CallToolRequest, in createTestPlanInput) (*sdkmcp.CallToolResult, model.TestPlan, error) {
	plan, err := s.services.Tests.CreatePlan(ctx, service.CreateTestPlanInput{ProjectID: in.ProjectID, TestType: in.TestType, Title: in.Title})
	if err != nil {
		s.logError("create_test_plan", err)
		return nil, model.TestPlan{}, err
	}
	return nil, *plan, nil
}

type submitTestReportInput struct {
	ProjectID string `json:"project_id" jsonschema:"项目 ID"`
	TestType  string `json:"test_type" jsonschema:"测试类型"`
	Summary   string `json:"summary,omitempty" jsonschema:"测试总结"`
}

func (s *Server) toolSubmitTestReport(ctx context.Context, _ *sdkmcp.CallToolRequest, in submitTestReportInput) (*sdkmcp.CallToolResult, model.TestReport, error) {
	report, err := s.services.Tests.SubmitTestReport(ctx, service.SubmitTestReportInput{ProjectID: in.ProjectID, TestType: in.TestType, Summary: in.Summary})
	if err != nil {
		s.logError("submit_test_report", err)
		return nil, model.TestReport{}, err
	}
	return nil, *report, nil
}

func (s *Server) toolGetTestReport(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.TestReport, error) {
	report, err := s.services.Tests.GetReport(ctx, in.ID)
	if err != nil {
		s.logError("get_test_report", err)
		return nil, model.TestReport{}, err
	}
	return nil, *report, nil
}

// ---- review -----------------------------------------------------------------

type submitReviewInput struct {
	ProjectID       string   `json:"project_id" jsonschema:"项目 ID"`
	TaskID          string   `json:"task_id,omitempty" jsonschema:"任务 ID"`
	ReviewerAgentID string   `json:"reviewer_agent_id,omitempty" jsonschema:"审查 Agent ID"`
	CommitHash      string   `json:"commit_hash" jsonschema:"对应的 Git commit"`
	Status          string   `json:"status,omitempty" jsonschema:"pending/in_progress/approved/rejected"`
	Summary         string   `json:"summary,omitempty" jsonschema:"审查摘要"`
	Findings        []string `json:"findings,omitempty" jsonschema:"审查意见"`
	Approved        bool     `json:"approved,omitempty" jsonschema:"是否通过（等价于 status=approved）"`
}

func (s *Server) toolSubmitReview(ctx context.Context, _ *sdkmcp.CallToolRequest, in submitReviewInput) (*sdkmcp.CallToolResult, model.Review, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Review{}, err
	}
	reviewerID := in.ReviewerAgentID
	if p.IsAgent() {
		// An agent token can only review as itself.
		reviewerID = p.AgentID
	}
	review, err := s.services.Reviews.Submit(ctx, service.SubmitReviewInput{
		ProjectID: in.ProjectID, TaskID: strPtr(in.TaskID), ReviewerAgentID: strPtr(reviewerID),
		CommitHash: in.CommitHash, Status: in.Status, Summary: in.Summary,
		Findings: in.Findings, Approved: in.Approved,
	})
	if err != nil {
		s.logError("submit_review", err)
		return nil, model.Review{}, err
	}
	return nil, *review, nil
}

func (s *Server) toolGetReview(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, model.Review, error) {
	review, err := s.services.Reviews.Get(ctx, in.ID)
	if err != nil {
		s.logError("get_review", err)
		return nil, model.Review{}, err
	}
	return nil, *review, nil
}

// ---- event ------------------------------------------------------------------

type projectEventsInput struct {
	ProjectID string `json:"project_id" jsonschema:"项目 ID"`
}

func (s *Server) toolGetProjectEvents(ctx context.Context, _ *sdkmcp.CallToolRequest, in projectEventsInput) (*sdkmcp.CallToolResult, eventsOut, error) {
	events, err := s.services.Events.List(ctx, &in.ProjectID, "")
	if err != nil {
		s.logError("get_project_events", err)
		return nil, eventsOut{}, err
	}
	return nil, eventsOut{Events: events}, nil
}

func (s *Server) toolGetPendingEvents(ctx context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, eventsOut, error) {
	events, err := s.services.Events.Pending(ctx)
	if err != nil {
		s.logError("get_pending_events", err)
		return nil, eventsOut{}, err
	}
	return nil, eventsOut{Events: events}, nil
}

func (s *Server) toolAckEvent(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, statusOut, error) {
	if err := s.services.Events.Ack(ctx, in.ID); err != nil {
		s.logError("ack_event", err)
		return nil, statusOut{}, err
	}
	return nil, statusOut{Status: "acknowledged"}, nil
}

// ---- task execution context ------------------------------------------------

func (s *Server) toolGetTaskContext(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, service.TaskContext, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, service.TaskContext{}, err
	}
	taskCtx, err := s.services.Tasks.TaskContext(ctx, in.ID)
	if err != nil {
		s.logError("get_task_context", err)
		return nil, service.TaskContext{}, err
	}
	return nil, *taskCtx, nil
}

func (s *Server) toolListTaskExecutions(ctx context.Context, _ *sdkmcp.CallToolRequest, in idInput) (*sdkmcp.CallToolResult, []model.Execution, error) {
	if _, err := s.principal(ctx); err != nil {
		return nil, nil, err
	}
	execs, err := s.services.Tasks.ListTaskExecutions(ctx, in.ID)
	if err != nil {
		s.logError("list_task_executions", err)
		return nil, nil, err
	}
	return nil, execs, nil
}

type taskIDInput struct {
	TaskID string `json:"task_id" jsonschema:"任务 ID"`
}

func (s *Server) toolRequestTaskExecution(ctx context.Context, _ *sdkmcp.CallToolRequest, in taskIDInput) (*sdkmcp.CallToolResult, model.Task, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Task{}, err
	}
	if !p.IsAdmin() {
		return nil, model.Task{}, fmt.Errorf("request_task_execution is an administrator-only managed-agent operation")
	}
	task, err := s.services.Tasks.SubmitForExecution(ctx, in.TaskID)
	if err != nil {
		s.logError("request_task_execution", err)
		return nil, model.Task{}, err
	}
	return nil, *task, nil
}

func (s *Server) toolCancelTaskExecution(ctx context.Context, _ *sdkmcp.CallToolRequest, in taskIDInput) (*sdkmcp.CallToolResult, model.Task, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, model.Task{}, err
	}
	if err := requirePMOrAdmin(p); err != nil {
		return nil, model.Task{}, err
	}
	task, err := s.services.Tasks.Cancel(ctx, in.TaskID)
	if err != nil {
		s.logError("cancel_task_execution", err)
		return nil, model.Task{}, err
	}
	if s.services.Executions != nil {
		if _, err := s.services.Executions.CancelActiveByTask(ctx, task.ID); err != nil {
			s.logError("cancel_task_execution", err)
			return nil, model.Task{}, err
		}
	}
	return nil, *task, nil
}
