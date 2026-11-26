package mcp

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerResources registers project/task/bug/test-report resources as URI
// templates. Resource bodies are derived from the service layer, not from any
// cached MCP-local copy of state.
func (s *Server) registerResources() {
	s.sdk.AddResourceTemplate(&sdkmcp.ResourceTemplate{
		Name:        "project_resource",
		Description: "项目资源：overview / requirements / design / acceptance / roadmap",
		MIMEType:    "text/markdown",
		URITemplate: "project://{project_id}/{page}",
	}, s.readProjectResource)

	s.sdk.AddResourceTemplate(&sdkmcp.ResourceTemplate{
		Name:        "task_resource",
		Description: "任务详情",
		MIMEType:    "text/markdown",
		URITemplate: "task://{task_id}",
	}, s.readTaskResource)

	s.sdk.AddResourceTemplate(&sdkmcp.ResourceTemplate{
		Name:        "bug_resource",
		Description: "Bug 详情",
		MIMEType:    "text/markdown",
		URITemplate: "bug://{bug_id}",
	}, s.readBugResource)

	s.sdk.AddResourceTemplate(&sdkmcp.ResourceTemplate{
		Name:        "test_report_resource",
		Description: "测试报告详情",
		MIMEType:    "text/markdown",
		URITemplate: "test-report://{report_id}",
	}, s.readTestReportResource)
}

func (s *Server) readProjectResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	uri := ""
	if req.Params != nil {
		uri = req.Params.URI
	}
	projectID, page := parseResourceURI(uri)
	if projectID == "" {
		return nil, fmt.Errorf("invalid project resource URI: %s", uri)
	}
	project, err := s.services.Projects.Get(ctx, projectID)
	if err != nil {
		return nil, err
	}
	text := ""
	switch page {
	case "", "overview":
		summary, err := s.services.Projects.Status(ctx, projectID)
		if err != nil {
			return nil, err
		}
		text = fmt.Sprintf("# 项目概览：%s\n\n状态: %s\n成员: %d\n任务: %d\nBug: %d\n事件: %d\n\n%s",
			project.Name, project.Status, summary.Agents, summary.Tasks, summary.Bugs, summary.Events, project.Description)
	case "requirements":
		text = fmt.Sprintf("# %s 需求\n\n（需求文档以 Markdown 文件保存于项目工作目录）", project.Name)
	case "design":
		text = fmt.Sprintf("# %s 架构设计\n\n（架构设计文档以 Markdown 文件保存于项目工作目录）", project.Name)
	case "acceptance":
		text = fmt.Sprintf("# %s 验收\n\n（验收标准与结论记录于项目工作目录）", project.Name)
	case "roadmap":
		text = fmt.Sprintf("# %s 路线图\n\n（路线图文档以 Markdown 文件保存于项目工作目录）", project.Name)
	default:
		return nil, fmt.Errorf("unknown project resource page: %s", page)
	}
	return textResource(uri, "text/markdown", text), nil
}

func (s *Server) readTaskResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	uri := resourceURI(req)
	taskID, _ := parseResourceURI(uri)
	if taskID == "" {
		return nil, fmt.Errorf("invalid task resource URI: %s", uri)
	}
	task, err := s.services.Tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("# 任务：%s\n\n类型: %s\n优先级: %s\n状态: %s\n\n%s",
		task.Title, task.TaskType, task.Priority, task.Status, task.Description)
	return textResource(uri, "text/markdown", text), nil
}

func (s *Server) readBugResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	uri := resourceURI(req)
	bugID, _ := parseResourceURI(uri)
	if bugID == "" {
		return nil, fmt.Errorf("invalid bug resource URI: %s", uri)
	}
	bug, err := s.services.Bugs.Get(ctx, bugID)
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("# Bug：%s\n\n严重程度: %s\n优先级: %s\n状态: %s\n\n%s\n\n复现步骤:\n%s",
		bug.Title, bug.Severity, bug.Priority, bug.Status, bug.Description, bug.ReproductionSteps)
	return textResource(uri, "text/markdown", text), nil
}

func (s *Server) readTestReportResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	uri := resourceURI(req)
	reportID, _ := parseResourceURI(uri)
	if reportID == "" {
		return nil, fmt.Errorf("invalid test report resource URI: %s", uri)
	}
	report, err := s.services.Tests.GetReport(ctx, reportID)
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("# 测试报告\n\n类型: %s\n状态: %s\n环境: %s\n附件: %d\n\n%s",
		report.TestType, report.Status, report.Environment, report.AttachmentCount, report.Summary)
	return textResource(uri, "text/markdown", text), nil
}

func resourceURI(req *sdkmcp.ReadResourceRequest) string {
	if req.Params == nil {
		return ""
	}
	return req.Params.URI
}

// parseResourceURI extracts the first path component from a URI like
// project://abc123/overview, returning ("abc123", "overview").
func parseResourceURI(uri string) (string, string) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", ""
	}
	return u.Host, strings.TrimPrefix(u.Path, "/")
}

func textResource(uri, mimeType, text string) *sdkmcp.ReadResourceResult {
	return &sdkmcp.ReadResourceResult{
		Contents: []*sdkmcp.ResourceContents{
			{URI: uri, MIMEType: mimeType, Text: text},
		},
	}
}
