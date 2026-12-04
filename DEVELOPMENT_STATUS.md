# DEVELOPMENT_STATUS

## 当前开发阶段

- **当前阶段：TASK Phase 1–7 全部实现并测试通过；已补齐验收缺口（需求管理、备份、重启恢复、附件下载、stdio 日志）**

## 已完成模块

- Phase 1（项目基础框架）：Go 项目初始化、目录结构、配置读取与校验、slog 日志、SQLite 初始化与迁移、Chi 路由、Health API、统一错误处理与响应格式、请求/恢复中间件、稳定 ID 生成。
- Phase 2（核心业务模块）：Repository 层（project/agent/project_agents/task/task_dependencies/message/bug/event/artifact/test_plan/test_report/executions/api_tokens）、Project/Agent/Task/Message/Bug/Event/Test/Execution Service、Task 状态机、任务依赖与循环依赖检测、并发领取保证、Scheduler 基础调度、完整业务测试（含并发领取正确性测试，race 检测通过）。
- Phase 3（HTTP API）：第 8 章全部接口（系统/项目/Agent/任务/Bug/消息/测试/事件/执行），Bearer Token 认证与权限控制，统一错误响应，集成测试（真实 HTTP 请求验证完整流程与认证）。
- Phase 4（MCP Server）：官方 Go SDK `github.com/modelcontextprotocol/go-sdk` v1.8.0；stdio（`--mcp-stdio`）与 Streamable HTTP（`/api/v1/mcp`，与 REST 共用 Bearer Token）；Project/Agent/Task/Bug/Test/Event 工具、URI 模板 Resources、Prompts；MCP 客户端集成测试（in-memory transport）。
- Phase 5（Agent Adapter / Executor）：Executor 接口；通用进程执行器（进程组清理、超时、取消、stdout/stderr 文件捕获、退出码）；Command/Claude Code/Codex/Hermes 适配器（参数依据实际安装 CLI 的 --help 核对）；Manager（并发上限、取消、状态持久化、关闭时等待）；接入 ExecutionService 与 HTTP API；执行器测试（成功/stdout/stderr/退出码/超时/取消/持久化）。
- Phase 6（测试与质量管理）：Review Service（必须关联 commit、DEV 不得自审通过、通过后任务进入 testing）；测试报告状态流转（pending/running/passed/failed/blocked）；失败报告可自动创建关联 Bug；Artifact 附件存储（大小限制、文件名清洗、路径穿越防护）；HTTP/MCP review 工具；附件上传/查询接口；验收（ACCEPTANCE）通过自动完成任务；相应单元/集成/MCP 测试。
- Phase 7（完整协作流程验收）：`tests/acceptance` 使用真实 HTTP + 真实 MCP 会话跑通 PM 建项目/建任务 → DEV 领取/开发/提交 → REVIEW 审查通过 → QA 黑盒测试失败并自动建 Bug → 分配修复 → 修复并验证 → 回归通过 → ACCEPTANCE 验收通过并完成任务 → PM 完成项目，并校验事件链。新增 `POST /api/v1/projects/{id}/complete` 及 PROJECT_COMPLETED/TASK_COMPLETED(验收) 事件。

### 验收缺口补齐
- Requirement 模块：model/repository/service + HTTP CRUD（requirements），集成测试。
- 数据库备份：SQLite `VACUUM INTO` + `--backup` CLI；重启数据恢复测试与快照可读性测试。
- 附件下载：`GET /api/v1/artifacts/{id}`，读取时校验存储根目录。
- stdio MCP 修复：stdio 模式日志改写到 stderr，保证 stdout 仅含 JSON-RPC；真实二进制 initialize 握手通过。
- Token 管理：签发（原始值一次性返回）/列表（不含哈希）/启用禁用接口；修正授权中间件过严问题（改为仅认证 + Handler 按端点鉴权），支持窄权限 Token。
- 增强功能：系统状态含数据库健康与统计计数；调度 API（ready/auto-assign）；列表分页（limit/offset，上限 500）；MCP 需求工具（create/get/list requirement）。均已测试通过（含 race）。

## 未完成模块 / 未验证项

- 跨机器 HTTP 访问：本环境沙箱限制 loopback/网络，未能做多机联调；接口与认证已按标准实现并有集成测试。
- 外部 CLI（Claude Code/Codex/Hermes）真实 API 凭证下的端到端执行（需凭证）；通用执行器与状态管理已测试。

## 当前问题

- 无阻塞问题。
- 本环境 Shell 沙箱禁止对 loopback 发起 TCP 连接，因此 curl 直连本机端口会超时；HTTP 功能通过真实 HTTP 请求的集成测试（httptest）在进程内验证，覆盖认证、CRUD、任务状态机、Bug、执行记录等流程。
- MCP Streamable HTTP 的 Token 由 REST 中间件统一校验；stdio 模式依赖本机权限，不额外做 token 校验（本地可信）。

## 测试结果

- `go build ./...`：通过。
- `go test ./...`：全部通过，包括：
  - Phase 1 单元测试（config / database / id / dto / api）
  - Phase 2 业务测试（核心流程、并发领取唯一性、状态机拒绝非法跳转）
  - Phase 3 集成测试（真实 HTTP 请求：项目/Agent/任务/Bug/事件/执行 + 认证 401/无效 Token）
  - Phase 4 MCP 测试（MCP 客户端连接真实 MCP Server：工具发现、任务流程、Bug、资源、Prompt）
  - Phase 5 Executor 测试（成功/stdout/stderr/退出码/超时/取消/状态持久化）
  - 跨传输功能测试：MCP 与 HTTP 共用同一 Service Layer 的数据一致性；HTTP+MCP 混合的 PM/DEV/QA 工作流
- 并发正确性：`go test -race ./internal/service/` 多次运行通过（单连接串行化保证不重复分配）。
- Phase 7 验收：`go test ./tests/acceptance/` 通过完整协作流程；`go test -race` 覆盖 service/integration/mcp 亦通过。
- `go vet ./...`：通过。覆盖率示例：api 98.6%、dto 100%、config 64.9%、database 68.1%、id 83.3%（详见 docs/TEST_REPORT.md）。

## 下一步计划

1. 完成 Phase 5：Agent Adapter（Executor 接口、通用进程、Claude Code/Codex/Hermes 适配、超时/取消/输出捕获）。
2. 完成 Phase 6：Review Service、Test Report 与附件管理、Bug 与测试关联、Bug 修复与重新测试流程、Acceptance 流程。
3. 完成 Phase 7：完整协作流程端到端测试（HTTP + MCP）与验收文档。
4. 完善 docs/ 全套文档、测试报告与已知问题清单。

## 已知技术风险

- SQLite 采用单连接串行化以保证并发领取任务不重复分配；若后续需要更高并发读取，需调整连接池策略并重新验证。
- MCP 官方 Go SDK 版本需在 Phase 4 实际验证接口；第一阶段未引入该依赖，避免过早锁定。
- 各外部 CLI（Claude Code / Codex / Hermes）的官方命令行参数在 Phase 5 需基于实际安装版本核对，不允许凭空假设。
- 日志当前输出到 stdout（JSON 或文本），后续如需结构化日志采集可平滑调整 internal/logging 封装。

## Executor / Task / Event 集成（2026-12-01）

- 新增进程内 Dispatcher：消费持久化的 `TASK_EXECUTION_REQUESTED` 事件，自动创建 Execution 并启动 Agent Adapter；HTTP 与 MCP 共用同一 TaskService/Dispatcher。
- 任务执行请求：`POST /api/v1/tasks/{id}/execute`；MCP `request_task_execution` / `cancel_task_execution`。
- 执行结果回调：succeeded（`completed`）→ `submitted`；failed/timeout → `failed`（可重试）；cancelled → `assigned`；状态与事件在同一事务内写入。
- 事件扩展：task_id / execution_id / agent_id / actor_type / actor_id，以及 dispatch_status / attempts / started_at；新增 `EXECUTION_STARTED/COMPLETED/FAILED/TIMEOUT/CANCELLED`、`REVIEW_CREATED`。
- 任务上下文：`GET /api/v1/tasks/{id}/context`、MCP `get_task_context`，包含 project/agent/dependencies/messages/reviews/bugs/git/artifacts/execution_history/acceptance_criteria。
- 并发与恢复：事件条件更新 claim + 创建 Execution 事务内检查同一任务无运行中执行；重启时恢复未处理事件、标记中断的执行失败；失败请求最终把任务置为可恢复的 failed。
- 缺陷修复：D1（DEV 自审/自审绕过）、D2（任务进度持久化）、D3（Review 仅允许 submitted 任务）、D8（事件记录 Agent/Actor）。
- 迁移：`0002_execution_task_event_extension.sql`；同时修复迁移记录逻辑，`schema_migrations` 现在真正写入已应用文件名，迁移可安全重复启动。
- Mock CLI：`tests/mockcli`；集成测试：`tests/dispatcher`（正常/失败重试/超时/取消/重复事件/并发/重启恢复/上下文/MCP 触发）。
- 验证结果：`go build ./...`、`go test ./...`、`go test -race ./...`、`go vet ./...` 全部通过。
- 不在本次范围：D5（Bug close API）、D6（项目级 Token 隔离）；真实 Claude/Codex/Hermes 凭证下的端到端执行仍未验证（测试使用 Mock CLI 走真实 Executor Adapter）。

## Manual Agent Integration + Web Admin Console（TASK-1，2026-12-04）

- Agent 专属 Token：Token 绑定单个 Agent，签发时校验 Agent 存在；`auth.Principal` 从 Token 上下文推导身份，MCP 工具不再信任客户端声明的 `agent_id`。
- MCP 身份化：`agent_heartbeat`、`get_agent_info`、`get_my_tasks`、`get_my_messages` 改为从认证上下文取 Agent；`claim/start/progress/submit/release` 在 Service 层校验任务归属；`assign/approve/cancel` 限 PM/管理员；`request_task_execution` 限管理员。
- 新增 MCP `send_message`：发送者来自 Token，支持 Agent→Agent / 任务关联消息。
- 角色配置：迁移 `0003` 新增 `roles` 表并幂等播种 9 个默认角色；角色 CRUD（HTTP）与 `allowed_task_types` 服务端校验；Agent 通过 `role` 绑定角色。
- Agent Presence：心跳可配置超时（`agent.heartbeat_timeout`，默认 90s）；按持久状态 + 心跳新鲜度 + 当前任务推导 online/busy/offline/disabled/error。
- Web 管理控制台 `/admin`：Go `embed.FS` + `html/template` + 原生 CSS/JS；管理员 Token 登录（服务端 Session、HttpOnly Cookie、CSRF）；Dashboard/Projects/Tasks/Agents/Roles/Messages/Events/Settings；Agent Token 签发（一次性展示）与撤销。
- MCP Session 隔离：在 `/api/v1/mcp` 外层接入 SDK `auth.RequireBearerToken`，以 Token 绑定的 UserID 防止 Session 串用。
- 文档：`docs/MANUAL_AGENT_SETUP.md`、`docs/MANUAL_AGENT_MILESTONE_REPORT.md`。
- 新增测试：`tests/manualagent/identity_test.go`（默认角色、Token 绑定/撤销、任务归属、角色权限）；既有 MCP/验收/集成测试改为以管理员 Token 上下文连接。
- **验证状态**：受本执行环境安全分类器持续限流影响，`go build ./...`、`go test ./...`、`go test -race ./...`、`go vet ./...` 尚未成功执行；代码处于“已实现、待编译验证”状态。真实 Hermes/Claude Code/Codex 客户端联调未做。
