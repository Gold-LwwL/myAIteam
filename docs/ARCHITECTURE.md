# 架构设计

## 整体架构

Project Center 采用中心化服务架构：一个 Go 服务同时提供 HTTP API、MCP Server（后续阶段）与事件系统。

```text
Project Center (Go Server)
   |
   +-- HTTP API  (/api/v1)        MCP Server (stdin / Streamable HTTP, 后续阶段)
   +-- Event System (SQLite events)
          |
          +-- Service Layer (业务逻辑，HTTP 与 MCP 共用)
                +-- Project / Agent / Task / Message / Bug / Test / Event / Execution Services
                |
                +-- Repository Layer (SQLite 访问)
                    +-- database (初始化、迁移、健康检查)
                    +-- model (数据结构)
                    +-- storage / git / auth (文件与仓库关联)
```

外部 Agent 通过 HTTP API 或 MCP Server 接入，不需要运行在 Project Center 所在机器上。

## 分层边界

- `api`：HTTP 接口层（路由、中间件、Handler）。不直接写 SQL。
- `mcp`：MCP 协议层（后续阶段），Tools/Resources/Prompts 最终调用 Service Layer。
- `service`：业务逻辑层，拥有状态机与状态流转验证，事务化写入业务状态与事件。
- `repository`：数据访问层，仅被 Service 使用。
- `database`：SQLite 初始化、迁移、健康检查。
- `executor`：外部 Agent 执行适配层（后续阶段）。
- `event`：事件处理（第一版通过 HTTP 轮询获取事件）。
- `storage`：项目文件与测试附件管理。
- `git`：Git 仓库关联。
- `model`：业务数据结构。

HTTP API 与 MCP Server 共用同一套 Service Layer，不存在业务逻辑副本。

## 状态机

任务状态机仅允许以下流转，任意状态直接跳转都会被 Service 拒绝：

```
draft
  -> assigned -> in_progress -> submitted
  -> blocked (有原因) / cancelled
submitted -> reviewing -> testing -> completed
submitted -> rejected -> in_progress (退回返工)
in_progress -> failed -> (BUG_FIX 任务) -> in_progress
testing -> failed -> ... -> testing
任意非终态状态可进入 blocked；blocked 可回到 in_progress 或 pending。
```

Bug 状态机：open -> assigned/in_progress -> fixed -> retesting -> verified -> closed，
fixed/verified 可 reopen 回到 assigned/in_progress，closed 可回到 reopened。

## 一致性要求

- 重要业务状态变更与事件写入必须在同一数据库事务内完成。
- 所有任务状态以中心数据库为准。
- Agent 在线状态通过心跳 + 超时判断，不依赖数据库中的旧状态。
- 并发领取任务通过 `UPDATE ... WHERE status='pending' AND assigned_agent_id IS NULL`
  的原子条件保证，不允许重复分配。

## 安全

- HTTP API 使用 Bearer Token 认证，支持多个 Token，Token 可关联 Agent 与项目权限。
- Token 只存储 SHA-256 哈希，日志不输出完整 Token。
- 文件访问限制在项目目录内，防止路径穿越。
- 外部命令执行使用明确的工作目录与允许列表（后续阶段）。

## 任务执行闭环（Task–Executor–Event）

任务自动执行链路在单进程内完成，不引入额外中间件：

```text
HTTP/MCP -> TaskService.SubmitForExecution
         -> 事务内更新 Task 状态 + 写入 TASK_EXECUTION_REQUESTED
         -> 事务提交后通知 Dispatcher（Go channel）
Dispatcher -> 条件更新 claim 事件（数据库去重）
          -> 构建 TaskContext（task/project/agent/deps/messages/reviews/bugs/git/artifacts/history）
          -> ExecutionService.CreateTaskExecution（事务内校验无运行中 Execution）
          -> Executor Manager -> Agent Adapter（COMMAND / CLAUDE_CODE / CODEX / HERMES）
Executor -> 执行结束回调 Dispatcher -> TaskService.HandleExecutionResult
         -> 事务内更新 Task 状态并写入 TASK_* / EXECUTION_* 事件
```

关键约束：

- Task 状态以 `tasks` 表为准，Execution 状态以 `executions` 表为准，Event 只记录变化。
- 同一 Task 同时最多一个活跃 Execution（数据库事务 + 条件检查，不依赖 Go mutex）。
- 执行失败/超时把 Task 置为可恢复的 `failed`；取消把 Task 置为 `assigned`（若尚未被用户取消）。
- 服务启动时扫描活跃 Execution：Dispatcher 创建的执行标记为中断失败并写入事件；未处理事件重新回到 `pending`。
- `executions.origin` 区分 Dispatcher 自动执行与手动 Execution API，避免手动执行误改任务状态。
