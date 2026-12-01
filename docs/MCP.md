# MCP 接入说明

> 状态：Phase 4 已实现。MCP Server 与 HTTP API 共用同一套 Service Layer（不存在独立业务逻辑副本）。

## 协议

- MCP 使用 Go 官方 SDK：`github.com/modelcontextprotocol/go-sdk`（v1.8.0）。
- 支持两种传输：
  - `stdio`：本地 Agent，启动参数 `--mcp-stdio`。
  - `Streamable HTTP`：跨机器 Agent，挂载在 `POST /api/v1/mcp`，与 REST 共用 Bearer Token 认证与权限。
- MCP 不提供任务调度、数据库管理与事件持久化，所有工具调用最终调用内部 Service Layer。

## 启动方式

```bash
# 本地 stdio 模式
go run ./cmd/server --mcp-stdio --config configs/config.example.toml

# Streamable HTTP 模式（随 HTTP 服务启动，位于 /api/v1/mcp）
go run ./cmd/server --config configs/config.example.toml
```

Streamable HTTP 客户端需要携带 `Authorization: Bearer <token>`，Token 可通过
`./bin/project-center --issue-token` 获取。

## 已实现的工具

- Project：create_project / get_project / list_projects / get_project_status
- Requirement：create_requirement / get_requirement / list_requirements
- Agent：register_agent / agent_heartbeat / get_agent_info / get_my_tasks / get_my_messages
- Task：create_task / assign_task / claim_task / release_task / start_task / report_progress / submit_result / request_task_execution / cancel_task_execution / get_task / get_task_context / list_task_executions / list_tasks / get_task_dependencies
- Bug：create_bug / get_bug / list_bugs / assign_bug / report_bug_fixed / reopen_bug
- Test：create_test_plan / submit_test_report / get_test_report
- Review：submit_review / get_review
- Event：get_project_events / get_pending_events / ack_event

## 已实现的 Resources（URI 模板）

```
project://{project_id}/overview
project://{project_id}/requirements
project://{project_id}/design
project://{project_id}/acceptance
project://{project_id}/roadmap
task://{task_id}
bug://{bug_id}
test-report://{report_id}
```

## 已实现的 Prompts

```
analyze_requirements
design_architecture
implement_task
review_code
whitebox_test
blackbox_test
analyze_bug
acceptance_test
```

## 测试

`internal/mcp/server_test.go` 使用 MCP 客户端通过 in-memory transport 连接真实 MCP Server，验证：
工具发现、create_task/claim_task/report_progress/submit_result 流程、create_bug、资源读取、Prompt 列表与展开。

## 工具（计划）

- Project：create_project / get_project / list_projects / get_project_status
- Requirement：create_requirement / get_requirement / list_requirements
- Agent：register_agent / agent_heartbeat / get_agent_info / get_my_tasks / get_my_messages
- Task：create_task / assign_task / claim_task / release_task / start_task / report_progress / submit_result / request_task_execution / cancel_task_execution / get_task / get_task_context / list_task_executions / list_tasks / get_task_dependencies
- Bug：create_bug / get_bug / list_bugs / assign_bug / report_bug_fixed / reopen_bug
- Review：submit_review / get_review
- Test：create_test_plan / submit_test_report / get_test_report
- Review：submit_review / get_review
- Event：get_project_events / get_pending_events / ack_event

## Resources（计划）

```
project://{project_id}/overview
project://{project_id}/requirements
project://{project_id}/design
project://{project_id}/acceptance
project://{project_id}/roadmap
task://{task_id}
bug://{bug_id}
test-report://{report_id}
```

## Prompts（计划）

```
analyze_requirements
design_architecture
implement_task
review_code
whitebox_test
blackbox_test
analyze_bug
acceptance_test
```

## 工具与权限

MCP 工具与 HTTP API 共用同一套 Service，因此复用相同的 Token 认证与权限校验（Phase 4 通过 MCP 初始化参数传递 Token）。
