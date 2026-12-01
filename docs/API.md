# HTTP API

## 通用约定

- 基础路径：`/api/v1`
- 认证：所有 `/api/v1` 接口需要 `Authorization: Bearer <token>`。
- 时间：统一保存为 UTC，接口使用 ISO 8601（RFC 3339）字符串。
- Content-Type：`application/json; charset=utf-8`
- 成功响应：返回业务对象的 JSON；写操作通常返回 201。
- 错误响应统一格式：

```json
{
  "success": false,
  "error": {
    "code": "TASK_ALREADY_CLAIMED",
    "message": "任务已经被其他 Agent 领取"
  }
}
```

常见错误码：`VALIDATION_ERROR`（400）、`UNAUTHORIZED`（401，缺少/无效 token）、`INVALID_TOKEN`（401）、`FORBIDDEN`（403，权限不足）、`NOT_FOUND`（404）、`INTERNAL_ERROR`（500）。

## 系统接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 健康检查（公开） |
| GET | `/healthz` | 健康检查别名（公开） |
| GET | `/api/v1/system/info` | 服务信息 |
| GET | `/api/v1/system/status` | 服务运行状态，含 `database`（ok/unavailable）与 `counts`（各表数量） |

列表接口支持可选分页：`?limit=&offset=`（limit 上限 500）。适用于 `/projects`、`/agents`、`/tasks`、`/bugs`、`/events` 等。

## 调度接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/scheduler/ready?project_id=` | TASK_READ | 查询依赖已满足的可执行任务 |
| POST | `/api/v1/scheduler/auto-assign` | TASK_ASSIGN | 自动分配一个就绪任务给候选 Agent（body：`project_id`、`agent_ids`、`role`） |

## 项目接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/projects` | PROJECT_WRITE | 创建项目 |
| GET | `/api/v1/projects` | PROJECT_READ | 查询项目列表 |
| GET | `/api/v1/projects/{id}` | PROJECT_READ | 查询项目 |
| PUT | `/api/v1/projects/{id}` | PROJECT_WRITE | 修改项目 |
| DELETE | `/api/v1/projects/{id}` | PROJECT_WRITE | 删除项目 |
| POST | `/api/v1/projects/{id}/complete` | PROJECT_WRITE | 完成项目（验收通过） |
| GET | `/api/v1/projects/{id}/status` | PROJECT_READ | 项目状态汇总 |
| GET | `/api/v1/projects/{id}/agents` | PROJECT_READ | 项目成员 Agent |
| GET | `/api/v1/projects/{id}/tasks` | PROJECT_READ | 项目任务 |
| GET | `/api/v1/projects/{id}/bugs` | PROJECT_READ | 项目 Bug |
| GET | `/api/v1/projects/{id}/events` | PROJECT_READ | 项目事件 |

创建项目请求示例：

```json
{ "name": "Demo", "description": "演示项目", "repository_url": "", "working_directory": "" }
```

## 需求接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/requirements` | PROJECT_WRITE | 创建需求 |
| GET | `/api/v1/requirements?project_id=` | PROJECT_READ | 查询项目需求 |
| GET | `/api/v1/requirements/{id}` | PROJECT_READ | 查询需求 |
| PUT | `/api/v1/requirements/{id}` | PROJECT_WRITE | 修改需求 |
| DELETE | `/api/v1/requirements/{id}` | PROJECT_WRITE | 删除需求 |

## Agent 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/agents` | PROJECT_WRITE | 注册 Agent |
| GET | `/api/v1/agents` | TASK_READ | 查询 Agent 列表 |
| GET | `/api/v1/agents/{id}` | TASK_READ | 查询 Agent |
| PUT | `/api/v1/agents/{id}` | PROJECT_WRITE | 修改 Agent |
| POST | `/api/v1/agents/{id}/heartbeat` | TASK_READ | 心跳 |
| POST | `/api/v1/agents/{id}/status` | PROJECT_WRITE | 更新状态（offline/online/busy/disabled/error） |
| GET | `/api/v1/agents/{id}/tasks` | TASK_READ | Agent 待办任务 |
| GET | `/api/v1/agents/{id}/messages` | TASK_READ | Agent 消息 |

## 任务接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/tasks` | TASK_CREATE | 创建任务 |
| GET | `/api/v1/tasks` | TASK_READ | 查询任务（可选 `project_id`） |
| GET | `/api/v1/tasks/{id}` | TASK_READ | 查询任务 |
| PUT | `/api/v1/tasks/{id}` | TASK_UPDATE | 修改任务 |
| POST | `/api/v1/tasks/{id}/assign` | TASK_ASSIGN | 分配（body: `agent_id`） |
| POST | `/api/v1/tasks/{id}/claim` | TASK_ASSIGN | 领取（body: `agent_id`） |
| POST | `/api/v1/tasks/{id}/release` | TASK_UPDATE | 释放 |
| POST | `/api/v1/tasks/{id}/start` | TASK_UPDATE | 开始 |
| POST | `/api/v1/tasks/{id}/progress` | TASK_UPDATE | 进度（body: `percent`） |
| POST | `/api/v1/tasks/{id}/submit` | TASK_UPDATE | 提交结果 |
| POST | `/api/v1/tasks/{id}/approve` | TASK_APPROVE | 批准完成 |
| POST | `/api/v1/tasks/{id}/reject` | TASK_UPDATE | 退回返工 |
| POST | `/api/v1/tasks/{id}/cancel` | TASK_UPDATE | 取消任务，并同时取消其运行中的 Execution |
| POST | `/api/v1/tasks/{id}/execute` | EXECUTION_CREATE | 提交自动执行请求（异步；记录 `TASK_EXECUTION_REQUESTED` 事件并唤醒 Dispatcher） |
| GET | `/api/v1/tasks/{id}/context` | TASK_READ | 查询任务的完整执行上下文（task/project/agent/dependencies/messages/reviews/bugs/git/artifacts/execution_history/acceptance_criteria） |
| GET | `/api/v1/tasks/{id}/executions` | TASK_READ | 查询任务的历史 Execution（保留全部重试记录） |
| GET | `/api/v1/tasks/{id}/dependencies` | TASK_READ | 查询依赖 |
| POST | `/api/v1/tasks/{id}/dependencies` | TASK_CREATE | 新增依赖（body: `depends_on_task_id`） |

提交结果请求示例：

```json
{
  "summary": "完成登录模块开发",
  "changed_files": ["src/login.go", "tests/login_test.go"],
  "git_commit": "commit-hash",
  "test_results": [],
  "artifacts": [],
  "notes": "等待代码审查"
}
```

任务状态机只允许以下流转（其余跳转一律拒绝）：

```
draft/pending -> assigned -> in_progress -> submitted -> reviewing/testing -> completed
测试失败: testing -> failed -> (BUG_FIX 任务) -> in_progress -> submitted -> testing
任意状态可在允许的集合内进入 blocked / cancelled / failed。
```

## Bug 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/bugs` | BUG_CREATE | 创建 Bug |
| GET | `/api/v1/bugs` | BUG_READ | 查询 Bug（可选 `project_id`、`status`） |
| GET | `/api/v1/bugs/{id}` | BUG_READ | 查询 Bug |
| PUT | `/api/v1/bugs/{id}` | BUG_UPDATE | 修改 Bug |
| POST | `/api/v1/bugs/{id}/assign` | BUG_UPDATE | 分配（body: `agent_id`） |
| POST | `/api/v1/bugs/{id}/fix` | BUG_UPDATE | 标记修复 |
| POST | `/api/v1/bugs/{id}/verify` | BUG_UPDATE | 验证通过 |
| POST | `/api/v1/bugs/{id}/reopen` | BUG_UPDATE | 重新打开 |
| POST | `/api/v1/bugs/{id}/attachments` | BUG_UPDATE | 上传 Bug 附件（multipart `file`） |
| GET | `/api/v1/bugs/{id}/attachments` | BUG_READ | 查询 Bug 附件 |

## 消息接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/messages` | PROJECT_WRITE | 发送消息 |
| GET | `/api/v1/messages` | TASK_READ | 查询消息（可选 `project_id`、`receiver_agent_id`、`task_id`） |
| GET | `/api/v1/messages/unread` | TASK_READ | 查询未读消息（`receiver_agent_id`） |
| POST | `/api/v1/messages/{id}/read` | TASK_READ | 标记已读 |

## 测试接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/tests/plans` | TEST_SUBMIT | 创建测试计划 |
| GET | `/api/v1/tests/plans` | TEST_READ | 查询测试计划 |
| POST | `/api/v1/tests/reports` | TEST_SUBMIT | 提交测试报告（可带 status；失败可 create_bug_on_failure） |
| GET | `/api/v1/tests/reports` | TEST_READ | 查询测试报告 |
| GET | `/api/v1/tests/reports/{id}` | TEST_READ | 查询测试报告 |
| POST | `/api/v1/tests/reports/{id}/status` | TEST_SUBMIT | 更新测试报告状态 |
| POST | `/api/v1/tests/reports/{id}/attachments` | TEST_SUBMIT | 上传截图/日志等附件（multipart `file`） |
| GET | `/api/v1/tests/reports/{id}/attachments` | TEST_READ | 查询报告附件 |
| GET | `/api/v1/artifacts/{id}` | PROJECT_READ | 下载附件内容（校验存储根目录） |

## 审查接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/reviews` | TASK_APPROVE | 提交代码审查结果（必须关联 commit） |
| GET | `/api/v1/reviews/{id}` | TASK_READ | 查询审查记录 |
| GET | `/api/v1/tasks/{id}/reviews` | TASK_READ | 查询任务的审查记录 |

审查规则：审查必须关联具体 Git commit；开发 Agent（role=DEV）不得作为最终批准者。审查通过后任务进入 testing，拒绝则退回 in_progress。

## 事件接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/events` | PROJECT_READ | 查询事件（可选 `project_id`、`event_type`） |
| GET | `/api/v1/events/pending` | PROJECT_READ | 未处理事件 |
| POST | `/api/v1/events/{id}/ack` | PROJECT_READ | 确认事件 |

## 执行接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/executions` | EXECUTION_CREATE | 创建执行记录 |
| GET | `/api/v1/executions` | EXECUTION_READ | 查询执行记录 |
| GET | `/api/v1/executions/{id}` | EXECUTION_READ | 查询执行记录 |
| POST | `/api/v1/executions/{id}/cancel` | EXECUTION_CANCEL | 取消执行 |
| GET | `/api/v1/executions/{id}/logs` | EXECUTION_READ | 获取执行日志 |

## Token 获取（测试辅助）

服务端提供一次性 Token 签发命令行开关，便于本地 curl 验证：

```bash
go run ./cmd/server --issue-token
# 输出: <raw-token>
```

后续可通过环境变量/配置提供 Token 管理界面（第一版不实现 Web 界面）。

## Token 接口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/tokens` | PROJECT_WRITE | 签发 Token（原始 Token 仅返回一次） |
| GET | `/api/v1/tokens` | PROJECT_WRITE | 查询 Token 元数据（不含哈希） |
| PUT | `/api/v1/tokens/{id}/status` | PROJECT_WRITE | 启用/禁用（body `{"enabled":bool}`） |

中间件只负责认证；各接口通过 handler 的权限校验（PROJECT_READ/TASK_READ/…）做授权，
因此可以签发权限范围较窄的 Token。

### 数据库备份

```bash
go run ./cmd/server --config configs/config.example.toml --backup ./data/project.backup.db
```

使用 SQLite `VACUUM INTO` 生成一致性快照；目标文件不得已存在。
