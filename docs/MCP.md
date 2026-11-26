# MCP 接入说明

> 状态：Phase 4 开发中。当前版本已提供 HTTP API；MCP Server 将在 Phase 4 完成，与 HTTP API 共用同一套 Service Layer（不存在独立业务逻辑副本）。

## 协议

- MCP 使用 Go 官方 MCP SDK 实现。
- 第一版支持：
  - `stdio`（本地 Agent）
  - `Streamable HTTP`（跨机器 Agent 优先使用）
- MCP 不提供任务调度、数据库管理与事件持久化，所有工具调用最终调用内部 Service Layer。

## 工具（计划）

- Project：create_project / get_project / list_projects / get_project_status
- Agent：register_agent / agent_heartbeat / get_agent_info / get_my_tasks / get_my_messages
- Task：create_task / assign_task / claim_task / release_task / start_task / report_progress / submit_result / get_task / list_tasks / get_task_dependencies
- Bug：create_bug / get_bug / list_bugs / assign_bug / report_bug_fixed / reopen_bug
- Review：submit_review / get_review
- Test：create_test_plan / submit_test_report / get_test_report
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
