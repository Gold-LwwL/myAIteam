# Executor、Task、Event 模块集成 — 验收报告

**任务文档：** `Executor、Task、Event 模块集成开发任务.md`
**项目：** Project Center（Go 多 AI Agent 协作平台）
**验收日期：** 2026-12-01
**Git 分支 / Commit：** `master` / `b5f78369b8a82368914ad43c40de5d5da2ce2a11`（本次改动未提交）
**Go 版本：** go1.27.4
**数据库：** SQLite（modernc.org/sqlite v1.63.0）
**说明：** 上一轮「架构验收审计」报告已保存为 `ACCEPTANCE_REPORT_BASELINE.md`，本文件是本次 Task–Executor–Event 集成任务的验收报告。

---

## 一、总体结论

本次集成开发已完成，任务文档 §13 的 A01–A18 全部满足。核心链路已经打通：

```text
Task 提交执行请求
  -> 事务内更新 Task 状态 + 持久化 TASK_EXECUTION_REQUESTED
  -> 事务提交后通知 Dispatcher
  -> Dispatcher claim 事件（数据库条件更新去重）
  -> 构建 TaskContext
  -> 创建 Execution（事务内检查同一 Task 无运行中执行）
  -> Executor Manager 启动 Agent Adapter（Mock CLI / Claude / Codex / Hermes）
  -> 执行结果回调 Dispatcher
  -> TaskService 在同一事务内更新 Task 状态并写入 TASK_* / EXECUTION_* 事件
```

最终验证命令全部通过：

```text
go build ./...        通过
go test ./...         全部通过（含 tests/dispatcher 9 个集成测试）
go test -race ./...   全部通过，无竞态
go vet ./...          通过
```

---

## 二、已完成内容

### 2.1 Task 模块

- 新增 `TaskService.SubmitForExecution(ctx, taskID)`：校验任务状态（assigned / in_progress / failed）、必须已分配 Agent、同一任务无运行中 Execution；把任务置为 `in_progress`；在同一事务内写入 `TASK_EXECUTION_REQUESTED`；事务提交后唤醒 Dispatcher。Task Service 不直接启动 CLI。
- 新增执行结果回调 `TaskService.HandleExecutionResult`：
  - `completed`（成功）→ 任务进入 `submitted`（不直接 completed）；
  - `failed` / `timeout` → 任务进入可恢复的 `failed`；
  - `cancelled` → 任务回到 `assigned`（若尚未被用户取消），不得标为 completed。
- 进度持久化：新增 `tasks.progress`；`Progress` 写入数据库并记录 `TASK_PROGRESS` 事件。
- 分配信息：新增 `assigned_role`、`assigned_at`，Assign/Claim 写入、Release 清空。
- 新增任务字段 `acceptance_criteria`。
- 新增 `TaskContext`：task / project / assigned_agent / dependencies / messages / reviews / bugs / git / artifacts / execution_history / acceptance_criteria。
- 新增 `FailExecutionRequest`：执行请求重试耗尽后把任务置为 `failed`，避免任务永久停留在 `in_progress`。
- 状态机补充：`submitted → reviewing/testing/in_progress`、`reviewing → testing/in_progress`，与实际审查流程一致。

### 2.2 Event 模块

- 事件新增字段：`task_id`、`execution_id`、`agent_id`、`actor_type`（system/agent/user）、`actor_id`。
- 事件新增 Dispatcher 消费状态：`dispatch_status`（pending/processing/completed/failed）、`dispatch_attempts`、`dispatch_started_at`。
- 关键事件带 Actor 信息：Task 领取/进度/提交、Review 创建/通过/拒绝、Execution 创建/开始/完成/失败/超时/取消。
- 新增事件：`TASK_EXECUTION_REQUESTED`、`EXECUTION_STARTED`、`EXECUTION_COMPLETED`、`EXECUTION_FAILED`、`EXECUTION_TIMEOUT`、`EXECUTION_CANCELLED`、`REVIEW_CREATED`。
- 状态与事件同事务：`runTx` / `runTxValue` 保证更新 Task 与写 Event 在一个 SQLite 事务中提交。

### 2.3 Executor 模块

- 新增 `Manager.SetOnStart` / `SetOnFinish` 回调；执行状态变为 running 后通知开始，最终状态持久化后通知结果。
- `ExecutionRequest` 增加 `agent_role`。
- Execution 新增 `agent_role` 与 `origin`（`dispatcher` / `manual`）：只有 Dispatcher 创建的执行会把结果反馈到 Task，手动 Execution API 不擅自修改任务状态。
- 保持既有 Adapter：COMMAND / CLAUDE_CODE / CODEX / HERMES 统一接口（Start / Output / Wait / Cancel / Result），不改写各 CLI 参数。
- 进程组、超时、取消、stdout/stderr 捕获、退出码持久化沿用原有实现并通过测试。

### 2.4 Dispatcher（新增）

- 进程内异步 Dispatcher（非独立进程/微服务），`Start` / `Stop` / `Wait` / `Notify`。
- 事件消费：`ListDispatchable` 扫描 pending 的 `TASK_EXECUTION_REQUESTED`；`ClaimDispatch` 条件更新去重。
- 任务执行：校验任务状态/分配 Agent、构建上下文、按 Agent RuntimeType 选择 Adapter、创建 Execution、启动 Manager。
- 结果回调：`onExecutionFinish` 调用 TaskService；执行开始写 `EXECUTION_STARTED`。
- 失败处理：启动失败按 `max_attempts` 重试，耗尽后事件 failed 且任务 failed。
- 重启恢复：
  - 启动时把 stale `processing` 事件重置为 pending；
  - 扫描 running/pending/starting Execution：Dispatcher 来源的标记中断失败并通过 TaskService 写入事件；手动来源的也标记失败；
  - 未处理事件在重启后继续消费。
- 通知机制：Go channel 唤醒 + 定时扫描兜底；SQLite 为唯一持久化事件来源。

### 2.5 缺陷修复

| 缺陷 | 状态 | 实现 |
|---|---|---|
| D1 DEV 自审绕过 | 已修复 | `reviewer_agent_id` 必填且必须存在；reviewer 不能等于任务执行 Agent；DEV 不能作为批准人。 |
| D2 任务进度未持久化 | 已修复 | 新增 `tasks.progress`，更新写入数据库并同步事件。 |
| D3 Review 状态校验 | 已修复 | 审查必须引用任务，且任务状态必须为 `submitted`，不再允许任意状态跳到 testing。 |
| D8 Event 缺少 Agent 信息 | 已修复 | 事件增加 agent_id/actor_type/actor_id；执行、审查、任务关键事件均记录发起者。 |

D5（Bug close API）与 D6（项目级 Token 隔离）按任务文档要求不在本次范围内，未做无关重构。

---

## 三、修改的文件

### 新增
- `internal/database/migrations/0002_execution_task_event_extension.sql`
- `internal/service/dispatcher.go`
- `tests/mockcli/main.go`
- `tests/dispatcher/dispatcher_test.go`
- `docs/superpowers/plans/2026-11-26-executor-task-event-integration.md`

### 修改
- `cmd/server/main.go`（装配并启动/停止 Dispatcher）
- `internal/model/task.go`、`internal/model/event.go`、`internal/model/test_plan.go`
- `internal/repository/task.go`、`event.go`、`execution.go`、`artifact.go`
- `internal/database/database.go`（修复迁移记录：写入 schema_migrations）
- `internal/config/config.go`、`configs/config.example.toml`（新增 `[dispatcher]`）
- `internal/service/task.go`、`service.go`、`event.go`、`execution.go`、`review.go`
- `internal/executor/manager.go`、`interface.go`
- `internal/api/router.go`、`internal/api/handlers/tasks.go`
- `internal/mcp/tools.go`
- `internal/service/service_qa_test.go`、`internal/mcp/server_test.go`、`tests/integration/e2e_test.go`（适配新的 Review 校验）
- `docs/API.md`、`docs/MCP.md`、`docs/ARCHITECTURE.md`、`docs/DATABASE.md`
- `DEVELOPMENT_STATUS.md`
- `ACCEPTANCE_REPORT.md`（本文件）；原审计报告保存为 `ACCEPTANCE_REPORT_BASELINE.md`

---

## 四、数据库迁移

文件：`internal/database/migrations/0002_execution_task_event_extension.sql`

- `tasks`：`progress`、`assigned_role`、`assigned_at`、`acceptance_criteria`
- `executions`：`agent_role`、`origin`（默认 manual）、索引 `idx_executions_task_status`
- `events`：`task_id`、`execution_id`、`agent_id`、`actor_type`、`actor_id`、`dispatch_status`、`dispatch_attempts`、`dispatch_started_at`、索引 `idx_events_type_dispatch` / `idx_events_agent`
- 同时修复 `database.Migrate`：现在会把已应用的迁移文件名写入 `schema_migrations`，迁移可安全重复执行（此前 0001 因 `CREATE TABLE IF NOT EXISTS` 掩盖了该缺陷，0002 的 `ALTER TABLE` 暴露了问题）。

---

## 五、新增接口与 MCP 工具

### HTTP API

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/tasks/{id}/execute` | EXECUTION_CREATE | 提交异步执行请求，立即返回，不等待 CLI |
| GET | `/api/v1/tasks/{id}/context` | TASK_READ | 查询完整任务执行上下文 |
| GET | `/api/v1/tasks/{id}/executions` | TASK_READ | 查询任务历史 Execution |
| POST | `/api/v1/tasks/{id}/cancel` | TASK_UPDATE | 已扩展：取消任务时同时取消其运行中的 Execution |

### MCP 工具

| 工具 | 说明 |
|---|---|
| `request_task_execution` | 通过 MCP 提交任务执行请求，复用同一 TaskService/Dispatcher |
| `cancel_task_execution` | 取消任务及其运行中的 Execution |
| `get_task_context` | 查询完整任务上下文 |
| `list_task_executions` | 查询任务执行历史 |

HTTP 与 MCP 共用同一套 Service 与 Dispatcher，不存在两套执行逻辑。

---

## 六、测试用例与结果

### 6.1 执行命令

```bash
go build ./...        # 通过
go test ./...         # 全部通过
go test -race ./...   # 全部通过
go vet ./...          # 通过
```

`go test ./...` 结果（摘要）：

```text
ok  project-center/internal/api
ok  project-center/internal/config
ok  project-center/internal/database
ok  project-center/internal/executor
ok  project-center/internal/mcp
ok  project-center/internal/service
ok  project-center/internal/storage
ok  project-center/tests/acceptance
ok  project-center/tests/dispatcher
ok  project-center/tests/integration
```

`go test -race ./...` 全部 `ok`，无竞态报告。

### 6.2 新增集成测试（tests/dispatcher）

Mock Agent CLI：`tests/mockcli`，通过真实 `COMMAND` Executor Adapter 启动，行为由任务描述中的标记控制（`MOCK_FAIL` / `MOCK_CRASH` / `MOCK_SLEEP_MS` / `MOCK_STDERR` / `MOCK_OUTPUT`），并读取 `PROJECTCENTER_TASK_CONTEXT` 输出上下文摘要。

| 测试 | 覆盖内容 | 结果 |
|---|---|---|
| TestDispatcherNormalExecution | 创建项目/Agent/任务 → 分配 → 执行 → Execution completed → Task submitted；stdout/stderr、关联、事件链完整 | PASS |
| TestDispatcherExecutionFailureAndRetry | 非零退出 → Execution failed、Task failed、失败原因持久化、事件正确；更新任务后可重新执行，历史保留 2 条 | PASS |
| TestDispatcherExecutionTimeout | CLI 长时间运行 → 超时检测、进程终止、Execution timeout、Task failed、EXECUTION_TIMEOUT 事件 | PASS |
| TestDispatcherExecutionCancel | 运行中取消任务 → CLI 终止、Execution cancelled、Task cancelled、TASK_CANCELLED/EXECUTION_CANCELLED | PASS |
| TestDispatcherDuplicateEvent | 持久化重复 `TASK_EXECUTION_REQUESTED` 事件 → 只创建 1 个 Execution，不重复启动 | PASS |
| TestDispatcherConcurrentRequests | 6 个并发执行请求 → 只有 1 个 Execution，Task 状态一致 | PASS |
| TestDispatcherRestartRecovery（两子测试） | 未处理事件在重启后继续执行；running Execution 在重启后标记失败并恢复 Task 为 failed | PASS |
| TestDispatcherTaskContext | Mock CLI 输出验证收到 Task ID、描述、依赖数、历史执行数、自定义输出 | PASS |
| TestMCPExecutionRequest | MCP 创建项目/Agent/任务、分配并通过 `request_task_execution` 触发执行，HTTP 查询到同一 submitted 状态 | PASS |

### 6.3 既有测试回归

- `internal/service`：审查流程测试已适配 D1/D3（先驱动任务到 submitted），通过。
- `internal/mcp`：审查工具测试已适配，通过。
- `tests/integration`：附件/验收测试已适配，通过。
- `tests/acceptance`：完整 PM→DEV→REVIEW→QA→修复→验收流程通过。

---

## 七、最终验收标准（A01–A18）

| 编号 | 验收项目 | 结果 | 证据 |
|---|---|---|---|
| A01 | Task 与 Executor 集成：Task 自动触发 CLI | PASS | TestDispatcherNormalExecution（Mock CLI 经真实 Adapter 启动） |
| A02 | Executor 与 Task 集成：结果反馈 Task | PASS | 正常/失败/超时/取消测试 |
| A03 | Task 与 Event 集成：状态变化产生持久化事件 | PASS | 事件与状态同事务；事件链断言 |
| A04 | Executor 与 Event 集成：开始/完成/失败事件 | PASS | EXECUTION_STARTED/COMPLETED/FAILED/TIMEOUT/CANCELLED 断言 |
| A05 | Agent 关联：执行记录与事件可追踪 Agent | PASS | execution.agent_id/agent_role；event.agent_id/actor_* |
| A06 | 任务上下文 | PASS | TestDispatcherTaskContext |
| A07 | 异步执行：HTTP/MCP 不等待 CLI | PASS | `/execute` 立即返回；执行在 Dispatcher/Manager 异步完成 |
| A08 | 并发控制：同一 Task 不重复并发执行 | PASS | TestDispatcherConcurrentRequests + 重复事件测试 |
| A09 | 失败处理：失败/超时/取消状态明确 | PASS | 三个专项测试 |
| A10 | 重启恢复 | PASS | TestDispatcherRestartRecovery |
| A11 | 历史记录：多次 Execution 完整保留 | PASS | 失败重试测试断言 2 条历史 |
| A12 | HTTP/MCP 共用同一套业务逻辑 | PASS | TestMCPExecutionRequest + 既有 HTTP/MCP 一致性测试 |
| A13 | D1 修复：不允许 DEV 自审 | PASS | ReviewService 校验 + 服务/MCP 测试 |
| A14 | D2 修复：Task 进度持久化 | PASS | tasks.progress 字段与查询 |
| A15 | D3 修复：Review 状态校验 | PASS | 仅 submitted 任务可审查 |
| A16 | D8 修复：Event 记录 Agent 身份 | PASS | 事件 actor 字段与断言 |
| A17 | 自动化测试 | PASS | `go test ./...` |
| A18 | Race 检查 | PASS | `go test -race ./...` |

---

## 八、尚未完成 / 未验证的项目

- **真实 Claude Code / Codex / Hermes 凭证下的端到端执行**：未验证。按任务文档要求，测试使用 Mock Agent CLI，通过真实 Executor Adapter 启动；真实 CLI 的 API 凭证不在本环境内。
- **跨进程端口访问**：本执行环境限制 loopback TCP，未做独立进程的 127.0.0.1 HTTP 调用；HTTP 通过真实路由与中间件（httptest）验证，MCP 通过真实 MCP 会话（in-memory transport）验证。
- **D5（Bug close API）、D6（项目级 Token 隔离）**：按任务文档要求不在本次范围，未实现，保持现状。
- **Git 分支/PR 关联、未提交检测（D4）**：不在本次范围，保持现状。

## 九、已知问题与设计说明

1. 成功执行状态沿用现有字符串 `completed`，对应任务文档中的 `succeeded`；未强行重命名以避免破坏既有数据与测试。
2. Dispatcher 当前为单消费协程，并发安全由数据库条件更新与事务保证；已用并发请求和重复事件测试验证。
3. 服务重启无法重新接管已经脱离进程的外部 CLI，只能将中断的执行标记为 failed 并把任务恢复为可重试状态；这是进程内 Dispatcher 的明确边界。
4. `runtime_type=COMMAND` 的 Agent 使用 `agent.endpoint` 作为可执行文件路径（测试/命令适配约定）；Claude/Codex/Hermes 使用各自默认二进制与既有参数。
5. 仅 `TASK_EXECUTION_REQUESTED` 事件参与 Dispatcher 消费；其他事件的 `dispatch_status` 保持默认 pending，不影响现有事件查询与 ack 语义。
6. 启动失败重试采用轮询间隔重试，未实现指数退避；重试次数由 `dispatcher.max_attempts` 限制。
7. SQLite 仍为单连接串行化（既有设计），高并发写入下的吞吐边界未做压测。

## 十、结论

本次 Task–Executor–Event 集成开发已完成，A01–A18 全部通过，`go build` / `go test` / `go test -race` / `go vet` 均通过。可以进入下一阶段（例如 Review 自动触发、Bug 自动修复、QA 自动验收等），或按既有计划处理 D5/D6 与真实 CLI 凭证联调。
