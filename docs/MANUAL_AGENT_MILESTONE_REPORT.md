# Manual Agent Integration + Web Admin Console — Milestone Report

## 1. 原项目已有功能

Project Center（Go + Chi + SQLite + MCP 官方 SDK）在进入本阶段前已具备：Go 后端、SQLite 持久化、HTTP API（Chi）、MCP Server（stdio + Streamable HTTP）、Agent 管理、任务管理（状态机/依赖/并发领取）、消息、Scheduler、Executor/Dispatcher（自动执行 Managed Agent）、事件记录、API Token（SHA-256 哈希）、备份、验收报告（见 `ACCEPTANCE_REPORT.md`）。

## 2. 本次新增功能

1. **Agent 专属 Token 与绑定**：Token 可绑定单个 Agent；签发时校验 Agent 存在；MCP/HTTP 身份从 Token 上下文推导（`auth.Principal`），Agent 不能声明自己的身份。
2. **统一 Principal**：`Principal{Type, ID, AgentID, Role, Permissions}`，HTTP 中间件与 MCP 工具共用；MCP 工具从 `context` 取身份。
3. **MCP 工具身份化**：`agent_heartbeat`/`get_agent_info`/`get_my_tasks`/`get_my_messages` 只接受空参数，身份来自 Token；`claim/start/progress/submit/release` 走 Service 归属校验；新增 `send_message`（发送者来自 Token）；`request_task_execution` 限管理员（Managed Agent 边界）。
4. **任务归属与角色权限（服务端）**：`TaskService` 增加 Principal 校验——Agent 只能操作分配给自己的任务；Assign/Approve/Cancel 限 PM/管理员；Claim 校验角色允许的任务类型（读取角色配置）。
5. **角色配置（Role Profile）**：新表 `roles`（迁移 0003）+ 默认 9 角色；角色 CRUD；角色绑定 Agent（`agents.role`）。
6. **Agent 在线状态**：心跳可配置超时（`agent.heartbeat_timeout`，默认 90s）；Presence 由持久状态 + 心跳新鲜度 + 当前任务推导（online/busy/offline/disabled/error），避免旧 `online` 永久残留。
7. **Web 管理控制台**（`/admin`）：Go `embed.FS` + 原生 HTML/CSS/JS；管理员登录（服务端 Session + HttpOnly Cookie + CSRF）；Dashboard / Projects / Tasks / Agents / Roles / Messages / Events / Settings；Token 一次性展示；Agent 连接配置说明。
8. **文档**：`docs/MANUAL_AGENT_SETUP.md`（Hermes/Claude Code/Codex/通用客户端接入）。

## 3. 修改的文件

新增：`internal/model/role.go`、`internal/repository/role.go`、`internal/service/role.go`、`internal/api/handlers/roles.go`、`internal/web/`（web.go/assets.go/handlers.go/forms.go + templates/* + static/*）、`internal/database/migrations/0003_roles_and_agent_identity.sql`、`docs/MANUAL_AGENT_SETUP.md`、`docs/MANUAL_AGENT_MILESTONE_REPORT.md`。

修改：`internal/auth/{token.go,principal.go}`、`internal/mcp/tools.go`、`internal/service/{task.go,agent.go,service.go}`、`internal/api/handlers/{services.go,tasks.go,router.go}`、`internal/config/config.go`、`configs/config.example.toml`、`cmd/server/main.go`、`internal/mcp/server_test.go`、`tests/acceptance/workflow_test.go`、`tests/integration/{e2e_test.go,api_test.go}`、`tests/dispatcher/dispatcher_test.go`。

## 4. 新增数据库迁移

`internal/database/migrations/0003_roles_and_agent_identity.sql`：创建 `roles` 表并幂等播种 9 个默认角色（`INSERT OR IGNORE`，可重复初始化）。`api_tokens.agent_id` 复用既有字段完成 Agent 绑定；迁移沿用现有 `schema_migrations` 记账机制。

## 5. 新增 HTTP API

- `GET/POST /api/v1/roles`、`GET /api/v1/roles/by-key/{key}`、`GET/PUT /api/v1/roles/{id}`（读 `PROJECT_READ`，写 `PROJECT_WRITE`）。
- Web 管理界面页面与表单：`/admin/*`（登录用 Token，Session Cookie + CSRF）。

## 6. 新增 MCP Tools

- `send_message`（以当前 Agent 身份发消息；project_id 可由 task/token 推导）。
- `request_task_execution` 改为管理员专属（Managed Agent 边界）。
- 身份工具改为从 Token 上下文取 Agent：`agent_heartbeat`、`get_agent_info`、`get_my_tasks`、`get_my_messages`（空参数）。
- `claim_task`/`submit_review` 的 `agent_id`/`reviewer_agent_id` 对 Agent Token 无效（仅管理员可指定），Agent 只能以自身身份操作。

## 7. Agent 身份认证设计

`Authorization: Bearer <AGENT_TOKEN>` → `TokenService.Validate`（哈希比对、禁用拒绝、绑定 Agent 时解析其 role）→ `auth.WithToken` 写入请求上下文 → MCP SDK 的 Streamable HTTP transport 将 `req.Context()` 传入会话 → MCP 工具内 `auth.PrincipalFromContext(ctx)` 得到 `Principal`。身份不信任客户端声明的 `agent_id`；Agent 只能以 Token 绑定的 Agent 操作，管理员 Token 才可为他人指定 Agent。

## 8. 角色权限设计

角色（Role）是职责与权限配置（`allowed_task_types`/`allowed_operations`/`system_instructions`），Agent 是具体实例并绑定一个 `role_key`。服务端在 `TaskService` 用 `RoleRepo.GetByKey` 校验角色可处理任务类型；未配置角色保持既有宽松行为（兼容旧数据）。

## 9. 管理界面页面说明

Dashboard（真实聚合：项目/任务/待处理/进行中/完成/失败/在线/忙碌/离线 + 最近事件与任务）；Projects（列表+创建）；Tasks（列表+创建）；Agents（列表+Presence+创建+签发 Token）；Roles（列表+创建）；Messages（列表+发送）；Events（时间线）；Settings（版本/地址/数据库/心跳超时/Token 列表与撤销）。数据全部来自服务端 Service，不虚构。

## 10. 测试命令

```bash
gofmt -w .
go build ./...
go test ./...
go test -race ./...
go vet ./...
```

## 11. 端到端测试过程（预期）

Admin 登录 → 创建项目 → 创建 4 个 Agent（Hermes-PM/Codex-DEV/Claude-REVIEW/Hermes-QA）→ 各签发 Token → 4 个 MCP Client 带各自 Token 连接 → 心跳 → 界面显示 Online → PM 建任务并分配 Codex-DEV → Codex `get_my_tasks`/`get_task_context`/`claim_task`/`start_task`/`report_progress`/`submit_result` → Claude-REVIEW 获取并提交 Review → QA 提交测试 → Agent 互发消息 → 界面刷新 → 重启服务 → 数据恢复 → 撤销 Codex-DEV Token → 其原 Token 访问 MCP 失败。

## 12. 已完成 / 未完成

已完成（代码）：身份与 Principal、MCP 身份工具与 send_message、任务归属与角色校验、角色配置与迁移、Agent Presence、Web 管理控制台（页面/表单/登录/Session/CSRF）、文档、既有测试的 Token 注入更新。

未完成/未验证（本会话）：受执行环境安全分类器限流影响，`go build`/`go test`/`go vet` 在本会话无法运行，因此上述新增代码**未经过编译与测试验证**；真实 Hermes/Claude Code/Codex 客户端联调未做。已按规范标记为未验证，未将未执行测试标为 PASS。

## 13. 真实客户端尚未验证的事项

- Hermes、Claude Code、Codex GUI/CLI 的真实 Streamable HTTP 客户端联调（连接、握手、tools/list、tools/call）。
- 真实客户端下心跳频率与 `heartbeat_timeout` 的实际表现。
- 跨机器（非 127.0.0.1）部署时 CORS/网络/防火墙与 Secure Cookie 的实际行为。

## 14. 启动命令与访问地址

```bash
go run ./cmd/server --config configs/config.example.toml
```

- Web 管理：`http://127.0.0.1:8090/admin`
- MCP：`http://127.0.0.1:8090/api/v1/mcp`
- 健康检查：`http://127.0.0.1:8090/health`

## 15. Hermes / Codex / Claude Code 连接方法

见 `docs/MANUAL_AGENT_SETUP.md`：统一使用 Streamable HTTP 端点 `http://127.0.0.1:8090/api/v1/mcp` + 各自专属 Token（`Authorization: Bearer <token>`）。各客户端配置字段以其当前版本为准；文档分别给出 Hermes/Claude Code/Codex/通用 Streamable HTTP 客户端的接入步骤与验证方法。