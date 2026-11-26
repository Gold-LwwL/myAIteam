package mcp

import (
	"context"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerPrompts registers reusable work templates. Prompts do not mutate task
// state; they only provide guidance to an agent.
func (s *Server) registerPrompts() {
	add := func(name, description, template string, args ...*sdkmcp.PromptArgument) {
		s.sdk.AddPrompt(&sdkmcp.Prompt{Name: name, Description: description, Arguments: args}, func(
			_ context.Context, req *sdkmcp.GetPromptRequest,
		) (*sdkmcp.GetPromptResult, error) {
			text := template
			if req.Params != nil {
				for k, v := range req.Params.Arguments {
					text = strings.ReplaceAll(text, "{{"+k+"}}", v)
				}
			}
			return &sdkmcp.GetPromptResult{
				Description: description,
				Messages: []*sdkmcp.PromptMessage{
					{Role: "user", Content: &sdkmcp.TextContent{Text: text}},
				},
			}, nil
		})
	}

	taskArg := &sdkmcp.PromptArgument{Name: "task_id", Description: "任务 ID", Required: false}
	projectArg := &sdkmcp.PromptArgument{Name: "project_id", Description: "项目 ID", Required: false}

	add("analyze_requirements", "分析需求并输出结构化需求与验收标准",
		"请阅读项目 {{project_id}} 的需求资源，识别功能需求、非功能需求、约束与风险，输出：\n1. 需求清单\n2. 验收标准\n3. 待澄清问题", projectArg)

	add("design_architecture", "根据需求设计架构",
		"请为项目 {{project_id}} 设计架构：模块划分、数据模型、接口、状态机、依赖关系与风险，并给出可执行的实施计划。", projectArg)

	add("implement_task", "实现一个开发任务",
		"请实现任务 {{task_id}}：先读取任务说明与依赖，编写代码与测试，提交结果时说明变更文件、commit 与测试结果。注意提交结果不等于完成，需等待审查与测试。", taskArg)

	add("review_code", "执行代码审查",
		"请审查任务 {{task_id}} 对应的 commit：检查正确性、边界条件、并发安全、错误处理、测试覆盖，输出 findings（严重程度 + 文件 + 行），并给出通过/拒绝建议。", taskArg)

	add("whitebox_test", "执行白盒测试",
		"请对任务 {{task_id}} 执行白盒测试：覆盖核心分支、异常路径、并发与资源释放；记录测试数据与结果，失败时创建 Bug。", taskArg)

	add("blackbox_test", "执行黑盒测试",
		"请以真实使用场景对任务 {{task_id}} 执行黑盒测试：验证启动、界面显示、中文编码、输入法、键鼠操作、快捷键、文件保存/重开、窗口缩放、异常退出恢复等；不能只依赖单元测试。", taskArg)

	add("analyze_bug", "分析并修复 Bug",
		"请分析 Bug {{task_id}}：复现问题、定位根因、给出修复方案与回归测试；修复后将 Bug 状态更新为 fixed，并等待重新测试。", taskArg)

	add("acceptance_test", "执行验收测试",
		"请对项目 {{project_id}} 执行验收：对照验收标准逐项验证，记录证据（截图/日志），出具通过或不通过结论。", projectArg)
}