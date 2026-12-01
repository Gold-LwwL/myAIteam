# Executor、Task、Event 三大模块集成 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将 Task、Executor、Event 三个模块真正连接成自动执行闭环：Task 可自动触发 Agent 执行、执行结果自动反馈给 Task、全过程通过 Event 持久化与可恢复，并修复 D1/D2/D3/D8。

**Architecture:** 在现有 Go 服务内部新增进程内 Dispatcher（Service 层，非独立进程/微服务），通过 Event Service 的持久化事件作为唯一触发源；Dispatcher 用「数据库条件更新 + 单连接串行事务」做并发与去重保护；Executor Manager 增加 Start/Finish 回调，将执行状态与结果回写后通知 Dispatcher，由 Dispatcher 在单事务内更新 Task 状态并写入事件，保证状态与事件一致。HTTP 与 MCP 共用同一 Task Service 与 Dispatcher，不另建执行逻辑。

**Tech Stack:** Go 1.27、`database/sql` + `modernc.org/sqlite`（WAL、单连接）、`log/slog`、`chi`、官方 MCP Go SDK；无新增中间件/第三方框架。

**Spec:** `Executor、Task、Event 模块集成开发任务.md`

## Global Constraints

- 必须基于当前项目增量开发，禁止推倒重写 Task/Executor/Event 模块、禁止引入微服务/Redis/RabbitMQ/Kafka/新调度框架。
- 复用现有 Service/Repository/Model/Executor Manager/Agent Adapter/SQLite/HTTP/MCP；Repository 不得直接调用其他模块 Repository。
- 状态以数据库为准：Task 状态以 Task 记录为准，Execution 状态以 Execution 记录为准，Event 只记录状态变化。
- 不能只发内存事件不持久化关键状态；事件必须与业务操作在同一 SQLite 事务内。
- 不因事件名不同重复建立语义相同的事件；执行成功状态沿用现有 `completed`（作为 succeeded 的映射值）。
- 所有测试必须使用独立临时 SQLite 数据库（`t.TempDir()`），不得依赖正式数据库。
- 不将真实 Token/密钥写入报告或代码。
- 不修改现有业务代码以外的无关模块；D5/D6 仅在其与执行链路直接交互时处理，不做无关重构。

## Review Focus

- **重复启动同一 Task 的并发执行 / 重复事件：** Dispatcher 必须用事件条件更新 + 创建 Execution 的事务条件（检查同 Task 是否已有 running Execution）做去重，测试见 Task 5/6。
- **事件写入成功但业务事务失败 / 业务成功但事件丢失：** 所有状态变更与事件写入必须在同一事务内，由 `runTxValue` 保证；测试断言事件与状态同时存在。
- **失败后 Task 永久 running：** 执行失败/超时/取消必须把 Task 恢复到可重新执行状态（failed/assigned），不能卡在 in_progress；测试见 Task 2。
- **HTTP/MCP 各自实现执行逻辑：** 两者都只调用同一 Task Service 与 Dispatcher，测试见 Task 9。
- **Agent 上下文不完整：** Dispatcher 必须把 Task/Project/Agent/Dependencies/历史 Execution/Review/Bug/Git/Artifact 组装进 Execution 上下文，测试见 Task 8。

---

### Task 1：Schema 与模型扩展（任务/事件/执行/调度配置）

**Files:**
- Create: `internal/database/migrations/0002_execution_task_event_extension.sql`
- Modify: `internal/model/task.go`、`internal/model/event.go`、`internal/model/execution.go`
- Modify: `internal/repository/task.go`、`internal/repository/event.go`、`internal/repository/execution.go`
- Modify: `internal/config/config.go`、`configs/config.example.toml`

**Interfaces:**
- 扩展后的 `model.Event` 字段：`TaskID *string`、`ExecutionID *string`、`AgentID *string`、`ActorType string`、`ActorID *string`（另保留既有字段）。
- 扩展后的 `model.Task` 字段：`Progress int`、`AssignedRole string`、`AssignedAt *time.Time`、`AcceptanceCriteria string`。
- 扩展后的 `model.Execution` 字段：`AgentRole string`。
- 事件表新增：`task_id, execution_id, agent_id, actor_type, actor_id`；任务表新增 `progress, assigned_role, assigned_at, acceptance_criteria`；执行表新增 `agent_role`；事件表新增 `dispatch_status, dispatch_attempts, dispatch_started_at`（消费状态）。

- [ ] **Step 1: 编写迁移 SQL（0002）**

```sql
CREATE TABLE IF NOT EXISTS events_ext_audit (-- 见下方，实际在 events 表上加列，这里以列变更体现
  -- events 新增列：task_id, execution_id, agent_id, actor_type, actor_id,
  -- dispatch_status DEFAULT 'pending', dispatch_attempts DEFAULT 0, dispatch_started_at
);
```

说明：由于 SQLite 新增列需迁移，迁移文件通过 `ALTER TABLE events ADD COLUMN ...`（可空列直接加列，非空用替换/默认值）完成；见实际 SQL。

- [ ] **Step 2: 更新 Event/Task/Execution 模型字段**

- [ ] **Step 3: 更新 Event/Task/Execution 的 Repository 列定义、扫描与写入**（含 dispatch 状态读写、`ListByTaskExecutions` 支持）。

- [ ] **Step 4: 在 Config 增加 Dispatcher 配置并补默认值/校验/示例文件**

```go
type DispatcherConfig struct {
    Enabled        bool          `toml:"enabled"`
    PollInterval   time.Duration `toml:"poll_interval"`
    MaxAttempts    int           `toml:"max_attempts"`
    DefaultTimeout time.Duration `toml:"default_timeout"`
}
// Config 增加 Dispatcher DispatcherConfig `toml:"dispatcher"`
// Default() 中 Dispatcher: {Enabled:true, PollInterval:5s, MaxAttempts:3, DefaultTimeout:3600s}
// Validate() 校验 PollInterval>0、MaxAttempts>=1
```

- [ ] **Step 5: 编译检查** `go build ./...` 退出码 0。

---

### Task 2：Task 执行请求、进度持久化、任务上下文

**Files:**
- Modify: `internal/service/task.go`（SubmitForExecution、进度持久化、TaskContext、assigned role/at 写入）
- Modify: `internal/repository/task.go`（配合进度/角色写入）
- Create: `internal/model/task.go` 已含字段（Task 1），新增 `SubmitTaskInput` 只含 taskID（与 spec 一致）。

**Interfaces:**
- Produces: `TaskService.SubmitForExecution(ctx, taskID string) (*model.Task, error)` —— 校验任务状态（assigned/in_progress/failed 可执行）、任务已分配 Agent、无 running Execution，把状态置为 in_progress，持久化，产生 `TASK_EXECUTION_REQUESTED` 事件，并通过 notifier 唤醒 Dispatcher。
- Produces: `TaskService.TaskContext(ctx, taskID) (*TaskContext, error)` 与 `TaskContext` 结构（见 Task 3 定义）。
- Produces: `TaskService.SetProgress(ctx, taskID, percent)`（进度持久化 + 事件）。
- Consumes: 任务状态机与既有 Task/Agent/Repository。

- [ ] **Step 1: 实现 `TaskContext` 结构并实现 `TaskService.TaskContext`**（字段见 Task 3 清单，任务查询复用现有 Service/Repository，不直连 SQL）。

- [ ] **Step 2: 实现 `TaskService.SubmitForExecution`**（校验、状态迁移、持久化、事件、notifier）

- [ ] **Step 3: 实现进度持久化 `SetProgress`/`Progress`（数据库写入 + 事件）**，并把 `AssignedRole`/`AssignedAt` 在 `Assign`/`Claim`/`Release`/`ClearAssignment` 中正确写入/清空。

- [ ] **Step 4: 测试** `go test ./internal/service/` 通过（含进度落库断言、提交执行状态迁移断言）。

---

### Task 3：任务上下文查询接口（HTTP + MCP）

**Files:**
- Modify: `internal/api/handlers/tasks.go`（新增路由处理）
- Modify: `internal/mcp/tools.go`（新增工具）
- Modify: `internal/api/router.go`（挂载新路由）
- Modify: `internal/mcp/server.go`（Services 增加 Dispatcher）

**Interfaces:**
- Produces: `GET /api/v1/tasks/{id}/context` 与 MCP 工具 `get_task_context`，返回 TaskContext（字段见 Task 1/2）。
- Produces: `GET /api/v1/tasks/{id}/executions` 与 MCP 工具 `list_task_executions`。

- [ ] **Step 1: 定义 `TaskContext` 模型并实现 `TaskService.TaskContext`**（含 task、project、assigned_agent、dependencies、messages、reviews、bugs、git、artifacts、execution_history、acceptance_criteria；空集合用空数组）。

- [ ] **Step 2: 实现 HTTP handler 与路由**（参数校验、复用 Service、统一错误）。

- [ ] **Step 3: 实现 MCP 工具 `get_task_context`、`list_task_executions`**（参数、结构化结果、复用 Service）。

- [ ] **Step 4: 编译 + 现有相关测试通过** `go build ./...`、`go test ./...`。

---

### Task 4：Executor 回调（执行开始/完成通知）

**Files:**
- Modify: `internal/executor/manager.go`（增加 OnStart/OnFinish 回调，调用后持久化与状态变更）
- Modify: `internal/executor/process.go`（执行状态保持 completed≡succeeded 映射）

**Interfaces:**
- Produces: `Manager.SetOnStart(func(ExecutionRequest))`、`Manager.SetOnFinish(func(ExecutionRequest, *ExecutionResult))`。
- OnStart：先更新 status 为 running 并调用回调；回调可生成 EXECUTION_STARTED 事件。OnFinish：先持久化最终状态，再调用回调，由回调统一做 Task 更新与事件写入（在事务内）。
- Manager 无回调时保持原有直接持久化行为（保证现有 executor 测试不破坏）。

- [ ] **Step 1: 实现 Manager 回调机制**（原 `repo.Finalize`/`UpdateStatus` 逻辑保留为无回调默认路径）。

- [ ] **Step 2: 测试** `go test ./internal/executor/` 通过（现有 TestManagerPersistsCompletion 等不变仍通过）。

---

### Task 5：Dispatcher（核心）

**Files:**
- Create: `internal/service/dispatcher.go`（Dispatcher 结构、Start/Stop/Notify、事件扫描、任务执行、结果回调、恢复）
- Modify: `internal/service/execution.go`（新增基于 Task 创建执行的事务方法、按 Task 取消活跃执行方法）
- Modify: `internal/service/task.go`（SetNotifier 回调；SubmitForExecution 调用）

**Interfaces:**
- Produces: `Dispatcher.Start(ctx) error`、`Dispatcher.Notify() error`、`Dispatcher.Stop() error`、`Dispatcher.Wait() error`。
- Consumes: TaskService、ExecutionService、EventService、AgentService、ProjectService、Executor.Manager（回调注册）。
- Dispatcher 不直接写 Repository、不直接改 Task/Executor 状态，全部通过 Service。

- [ ] **Step 1: 实现 Dispatcher 事件扫描与去重/并发保护**（条件更新 claim 事件、同 Task 已有 running Execution 检测、事件标记 completed/failed）。

- [ ] **Step 2: 实现 Dispatcher 任务执行**（构建上下文 → 选 Adapter → 创建 Execution → 启动 Executor → 等待结果 → 回调 HandleExecutionResult）。

- [ ] **Step 3: 实现执行结果回调 `HandleExecutionResult`**（succeeded→submitted，failed/timeout→failed 且可恢复，cancelled→assigned 且不得 completed；单事务内更新 Execution 最终状态 + Task 状态 + 事件 EXECUTION_*/TASK_*）。

- [ ] **Step 4: 实现服务重启恢复**（启动时重置 stale processing 事件、识别并恢复中断的 running Execution、扫描未处理事件）。

- [ ] **Step 5: 测试** `tests/dispatcher/dispatcher_test.go` 覆盖测试一～八（正常/失败/超时/取消/重复事件/并发/重启恢复/上下文），全部使用 Mock Agent CLI。

---

### Task 6：修复 D1/D2/D3/D8

**Files:**
- Modify: `internal/service/review.go`（D1 自审强制 + D3 状态校验）
- Modify: `internal/model/event.go` + `internal/service/event.go`（D8 事件 actor 字段，关键事件使用事件元信息写入）
- Modify: 已有事件 emit 调用点（确保 TASK_*/REVIEW_*/EXECUTION_* 关键事件带 task/execution/agent/actor 字段）

**Interfaces:**
- D1：`ReviewService.Submit` 要求 `reviewer_agent_id` 非空且为存在的 Agent，且不能等于任务 assigned_agent_id，DEV 不能作为 reviewer；否则返回 TxError。
- D3：`ReviewService.Submit` 要求任务存在且状态为 submitted；否则返回 TxError。
- D8：事件必须带 task_id/execution_id/agent_id/actor_type/actor_id（由 `emitEventMeta` 写入）。

- [ ] **Step 1: 实现 D1/D3 的 Review 校验**（修改 ReviewService.Submit 校验逻辑）。

- [ ] **Step 2: 实现 `emitEventMeta` 并让 Task/Review/Execution 关键事件走元信息写入**。

- [ ] **Step 3: 调整受影响既有测试使其符合新校验**（如先驱动任务到 submitted 再提交审查；不篡改业务逻辑）。

- [ ] **Step 4: 测试** 相关服务测试 + MCP/集成测试通过。

---

### Task 7：HTTP/MCP 触发与执行接口集成

**Files:**
- Modify: `internal/api/handlers/services.go`（Services 增加 Dispatcher）、`internal/api/handlers/tasks.go`（execute/context/executions）、`internal/api/handlers/executions.go`（可复用）
- Modify: `internal/api/router.go`（路由）
- Modify: `internal/mcp/server.go`、`internal/mcp/tools.go`（MCP 触发执行、取消执行、任务上下文）
- Modify: `internal/api/handlers/tasks.go` CancelTask（取消时取消活跃 Execution）

**Interfaces:**
- Produces:
  - `POST /api/v1/tasks/{id}/execute`：调用 TaskService.SubmitForExecution 并 Notify Dispatcher。
  - `POST /api/v1/tasks/{id}/cancel`：取消 Task 并取消其活跃 Execution（调用 ExecutionService 方法）。
- Produces: MCP 工具 `request_task_execution`、`cancel_task_execution`（复用 HTTP 逻辑，共享 Service）。

- [ ] **Step 1: 在 Services/Handler 中装配 Dispatcher**（TaskService.SetNotifier 在 main/测试栈中注册 Dispatcher.Notify）。

- [ ] **Step 2: 实现 HTTP 触发接口与取消接口**。

- [ ] **Step 3: 实现 MCP 工具**（request_task_execution、cancel_task_execution）。

- [ ] **Step 4: 编译 + 测试** `go build ./...`、`go test ./...`。

---

### Task 8：Mock Agent CLI 与集成测试

**Files:**
- Create: `tests/mockcli/main.go`（包 main，按任务上下文环境变量/任务描述判断执行模式：正常/失败/延迟/超时/异常退出）
- Create: `tests/dispatcher/dispatcher_test.go`
- Modify: `tests/integration/*`（受影响审查测试驱动到 submitted；保持数据一致性）

**Interfaces:**
- Mock CLI 通过现有 COMMAND Adapter（`RuntimeType=COMMAND` + `Endpoint`=二进制路径）启动；Dispatcher 对 COMMAND 把任务上下文写入环境变量 `PROJECTCENTER_TASK_CONTEXT`（JSON）并通过 `agent.Capabilities` 作为可选参数。
- 测试一～八的断言见任务描述。

- [ ] **Step 1: 编写 Mock CLI 程序**（支持正常/失败/延迟/超时/异常退出，输出到 stdout/stderr，退出码可配）。

- [ ] **Step 2: 编写测试一～八集成测试**（独立临时库、真实 Dispatcher、Mock CLI、断言状态/Execution/Event/stdout）。

- [ ] **Step 3: 运行全部测试** `go build ./...`、`go test ./...`、`go test -race ./...`、`go vet ./...` 全部通过。

---

### Task 9：装配、配置示例、文档与验收报告

**Files:**
- Modify: `cmd/server/main.go`（装配 Dispatcher、注册回调、启动/停止）
- Modify: `configs/config.example.toml`（补充 dispatcher 段）
- Modify: `docs/ARCHITECTURE.md`、`docs/API.md`、`docs/MCP.md`（新增接口与工具、Dispatcher 说明）
- Modify: `DEVELOPMENT_STATUS.md`（记录集成与修复）
- Create: `ACCEPTANCE_REPORT.md`（本次集成验收报告，含已完成内容/修改文件/迁移/新增接口/新增事件/测试/结果/未完成/已知问题/是否满足 A01-A18）
- Preserve: 将既有基线验收报告保存为 `ACCEPTANCE_REPORT_BASELINE.md`。

**Interfaces:**
- Produces: main 中 Dispatcher 启动；测试栈中 Dispatcher 注入；A01-A18 逐项结论。

- [ ] **Step 1: 保存基线报告并重命名**（`cp ACCEPTANCE_REPORT.md ACCEPTANCE_REPORT_BASELINE.md`）。

- [ ] **Step 2: 在 main 中装配 Dispatcher 并正确启动/停止**。

- [ ] **Step 3: 补充配置示例与文档。**

- [ ] **Step 4: 生成本次验收报告 `ACCEPTANCE_REPORT.md` 并逐项对照 A01-A18 给出结论。**
