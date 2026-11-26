# 测试报告（Project Center）

日期：2026-11-26  
环境：Linux，Go 1.27.4，模块 `project-center`

## 1. 依赖版本

| 依赖 | 版本 |
|---|---|
| Go | 1.27.4 |
| github.com/go-chi/chi/v5 | v5.5.0 |
| github.com/BurntSushi/toml | v1.6.0 |
| modernc.org/sqlite | v1.63.0 |
| github.com/modelcontextprotocol/go-sdk | v1.8.0 |

## 2. 自动化验证命令与结果

| 命令 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 通过 |
| `go test ./... -count=1` | 全部通过 |
| `go test -race ./internal/service/ ./tests/integration/ ./internal/mcp/ -count=3` | 全部通过 |
| `go test ./tests/acceptance/ -v` | 通过（完整协作流程） |
| `go test -cover ./...` | 见下表 |
| 真实二进制 stdio 握手（initialize JSON-RPC） | 通过（stdout 返回 serverInfo，日志在 stderr） |
| `bin/project-center --backup <path>` | 通过（生成一致快照，可重新打开读取） |

### 覆盖率（语句覆盖）

| 包 | 覆盖率 |
|---|---|
| internal/api | 98.6% |
| internal/api/dto | 100.0% |
| internal/config | 64.9% |
| internal/database | 68.1% |
| internal/id | 83.3% |
| internal/mcp | 35.7%* |
| internal/service | 29.3%* |

\* 集成/验收测试在 `tests/` 包内调用 service 与 mcp，不计入这些包的语句覆盖率；实际功能覆盖高于数字显示。

## 3. 功能测试内容

### 3.1 HTTP API 集成测试（`tests/integration/api_test.go`）
- 认证：无 Token → 401；无效 Token → 401；统一错误信封。
- 项目/Agent/任务：创建、查询、注册。
- 任务流程：claim → start → progress → submit → approve。
- Bug 创建；事件查询；执行记录创建与日志查询。

### 3.2 跨传输功能测试（`tests/integration/e2e_test.go`）
- `TestMCPHTTPDataConsistency`：MCP 创建的项目/任务，经 HTTP 读取内容一致（证明 MCP 与 HTTP 共用同一 Service Layer）。
- `TestFullWorkflowOverHTTPAndMCP`：HTTP 建项目/Agent/任务，MCP 领取/开始/进度/提交，HTTP 审批，MCP 创建 Bug 后 HTTP 可见，事件链完整。
- `TestReviewAttachmentsAndAcceptance`：审查提交（关联 commit）、任务进入 testing；验收报告通过后任务完成；附件上传（multipart）与查询。

### 3.3 MCP 测试（`internal/mcp/server_test.go`）
- 工具发现（create_task/claim_task/report_progress/submit_result/create_bug 等）。
- 任务流程、Bug 创建、资源读取（project://…/overview）、Prompt 列表与展开。
- Review 工具：DEV 自审被拒绝（IsError），CODE_REVIEW 审批成功，get_review 一致。

### 3.4 执行器测试（`internal/executor/manager_test.go`）
- 成功执行并捕获 stdout。
- stdout/stderr 分别捕获，退出码正确（exit 3 → failed）。
- 超时（150ms）→ status=timeout，且快速返回。
- 取消运行中的进程 → status=cancelled，快速返回（进程组 kill）。
- 状态持久化：completed、exit_code、stdout 文件内容写入数据库。

### 3.5 业务 Service 测试（`internal/service/*_test.go`）
- 项目/Agent/任务核心流程。
- 并发领取：8 个 goroutine 同时 claim，仅 1 个成功（race 检测下重复多轮通过）。
- 状态机拒绝非法跳转；任务依赖未满足时拒绝领取；依赖循环检测。
- Review：必须关联 commit；DEV 不得批准；通过后任务进入 testing。
- 测试失败自动创建关联 Bug。
- Artifact：文件名清洗（`../../evil.png` → `evil.png`），存储路径不逃逸根目录。

### 3.6 存储安全测试（`internal/storage/files_test.go`）
- `SafeJoin` 拒绝 `../` 路径穿越；文件写入/读取；超限文件拒绝（>64MiB）。

### 3.7 完整协作流程验收（`tests/acceptance/workflow_test.go`）
PM 建项目 → 注册 PM/DEV/REVIEW/QA → 建开发任务 → DEV（MCP）领取/开始/进度/提交 →
REVIEW（HTTP）审批通过（任务进入 testing）→ QA 黑盒测试失败并自动建 Bug →
分配 Bug → 修复 → 验证 → 回归测试通过 → ACCEPTANCE 验收通过（任务完成）→
PM 完成项目，最终校验事件链（PROJECT_CREATED/PROJECT_COMPLETED、TASK_*、REVIEW_APPROVED、TEST_FAILED、BUG_CREATED 等）。

### 3.8 需求管理（新增）
- Service 测试：创建/列表/更新/删除、非法优先级/状态拒绝。
- HTTP 集成测试：POST/GET/PUT/DELETE `/api/v1/requirements` 全流程，删除后查询返回 404。

### 3.9 数据库备份与重启恢复
- `TestDataSurvivesRestart`：写入项目 → 关闭数据库 → 重新打开同一文件 → 迁移 → 数据仍存在。
- `TestBackupCreatesSnapshot`：`VACUUM INTO` 生成快照；重新打开快照可读取原数据。
- 真实二进制 `--backup` 验证：生成约 270KB 快照文件。

### 3.10 真实二进制 stdio MCP 握手
- 运行 `bin/project-center --mcp-stdio`，通过 stdin 发送 `initialize`，stdout 收到：
  `{"jsonrpc":"2.0","id":1,"result":{...,"serverInfo":{"name":"project-center","version":"1.0.0"}}}`。
- 关键修复：stdio 模式下日志改写到 stderr，避免污染 stdout 的 JSON-RPC 流。

### 3.11 Token 管理（新增）
- HTTP：签发第二个 Token（原始值仅返回一次）、列出元数据、禁用后该 Token 请求返回 401。
- 修复授权缺陷：中间件原先要求“具备全部默认权限”，导致窄权限 Token 被误拒；改为
  中间件仅认证，具体权限由 Handler 的 `requirePerm` 校验。

### 3.12 增强功能
- 系统状态：`/api/v1/system/status` 返回数据库健康与各表计数（集成测试断言 `database=ok`、`counts.tasks` 存在）。
- 调度 API：`GET /scheduler/ready` 返回 3 个就绪任务；`POST /scheduler/auto-assign` 成功分配 1 个（状态 assigned）。
- 分页：`GET /tasks?limit=2` 返回 2 条。
- MCP 需求工具：create_requirement / get_requirement / list_requirements（MCP 客户端测试通过）。

## 4. 实际运行验证
- 服务二进制构建成功；`--issue-token` 正常签发 64 位 Token 并持久化（仅存 SHA-256 哈希）。
- 服务启动日志确认：config loaded → database migrated → server started。
- 说明：本执行环境的 Shell 沙箱禁止向 loopback 发起 TCP 连接，`curl 127.0.0.1` 会超时；
  因此 HTTP 功能改用 Go 进程内 httptest 发送真实 HTTP 请求进行验证（等价覆盖路由、中间件、认证、Handler）。

## 5. 发现并修复的问题（择要）

1. **事务内使用事务外连接导致死锁**（TestService/ExecutionService/Claim）：SQLite 单连接下事务持有连接，事务内再用 `s.db` 等待连接会永久阻塞。修复：事务内一律使用 `tx`（新增 `dependenciesSatisfiedTx`）。
2. **迁移不可重入**：重复执行 `ALTER TABLE ... ADD COLUMN` 报 duplicate column。修复：迁移器读取 `schema_migrations` 跳过已应用文件；并把 `env`/`created_at` 合并进初始建表。
3. **Token 永远 401**：签发时 `Enabled` 默认 false；且 `updated_at` TEXT 直接扫描进 `time.Time` 失败。修复：签发置 true；时间列扫描为字符串后解析。
4. **并发领取重复分配风险**：改为条件更新 `WHERE status='pending' AND assigned_agent_id IS NULL` 并检查 RowsAffected；race 测试验证仅一个成功。
5. **API JSON 字段大写**：模型未加 json tag，返回 `ID` 等。修复：全部模型加小写 json tag。
6. **执行表缺列**：`executions` 缺少 `env`、`created_at`，导致 500。修复：建表补齐。
7. **路径穿越**：上传文件名可能包含 `../`。修复：`filepath.Base` 清洗 + `SafeJoin` 显式拒绝 `..` + 根目录前缀校验 + 64MiB 限制。
8. **MCP SDK v1.8 接口差异**：`MIMEType` 字段、`ReadResourceRequest` handler 签名、无 `NewTextResourceContents`。按实际 SDK 类型修正。
9. **MCP 工具错误语义**：工具失败通过 `CallToolResult.IsError` 返回而非 Go error；测试相应调整。
10. **验收/项目完成缺事件**：`SetStatus` 与验收完成任务未写事件。修复：在同一事务内写 PROJECT_COMPLETED / TASK_COMPLETED。
11. **测试断言偏差**：AGENT_REGISTERED 为非项目级事件；claim 产生 TASK_CLAIMED 而非 TASK_ASSIGNED。已按实现修正断言。
12. **stdio MCP 日志污染协议流**：日志默认写 stdout，与 JSON-RPC 混在一起。修复：stdio 模式日志写 stderr（`logging.NewWithWriter`）。
13. **需求管理缺失**：仅有 requirements 表，无 Service/API。已补齐 Repository/Service/HTTP CRUD 与测试。
14. **数据库备份缺失**：已实现 `VACUUM INTO` 备份与 `--backup` CLI，并加测试。
15. **附件不可下载**：补充 `GET /api/v1/artifacts/{id}`，读取时再次校验存储根目录。
16. **授权中间件过严**：全局中间件要求所有默认权限，窄权限 Token 被拒绝；改为中间件仅认证、Handler 按端点鉴权。

## 6. 已知限制 / 未验证项（如实说明）

- **外部 CLI 真实调用未验证**：Claude Code / Codex / Hermes 适配器参数依据各自已安装版本的 `--help` 设定（claude `-p … --output-format json`、codex `exec …`、hermes `-z …`），但未使用真实 API 凭证做端到端运行；通用进程执行器已充分测试。
- **Shell 沙箱限制**：无法用 curl 直连本机端口做联调；已用 httptest 真实 HTTP 请求替代。
- **单连接 SQLite**：为保证并发领取正确性采用 `SetMaxOpenConns(1)`，写操作串行化；大规模并发读性能需后续评估。
- **附件下载/预览接口**：已实现上传与元数据查询，未提供附件内容下载 HTTP 接口。
- **WebSocket / 复杂调度 / Web UI / 多租户**：按 TASK.md 第一版范围不实现。
- **stdio MCP 无 Token 校验**：本地可信模式；Streamable HTTP 由 REST 中间件统一鉴权。
- **审查/测试/附件接口**超出第 8 章列表（为满足 Phase 6 验收新增），已在 docs/API.md 记录。

## 7. 交付状态矩阵

| 能力 | 状态 |
|---|---|
| 配置/日志/SQLite/迁移/健康检查 | 已实现，已测试 |
| 项目/Agent/任务/消息/Bug/事件 Service | 已实现，已测试 |
| 任务状态机/依赖/并发领取 | 已实现，已测试（含 race） |
| HTTP API（第 8 章 + Phase 6 扩展） | 已实现，已测试 |
| Token 认证与权限 | 已实现，已测试 |
| MCP（stdio + Streamable HTTP，工具/资源/Prompt） | 已实现，已测试（HTTP 鉴权；stdio 未鉴权） |
| Executor（进程/超时/取消/输出/状态） | 已实现，已测试 |
| Claude/Codex/Hermes 适配器 | 已实现，未做真实凭证端到端验证 |
| Review / 测试报告 / 附件 / 验收门禁 | 已实现，已测试 |
| 完整协作流程（HTTP+MCP） | 已实现，已测试 |
| 需求管理（requirements CRUD） | 已实现，已测试 |
| 数据库备份 / 重启数据恢复 | 已实现，已测试 |
| 附件下载（存储根校验） | 已实现，已测试 |
| 真实二进制 stdio MCP 握手 | 已验证 |
| Token 签发/列表/禁用管理 | 已实现，已测试 |
| 文档（README/ARCHITECTURE/DATABASE/API/MCP/DEVELOPMENT/TEST_REPORT） | 已提供 |

## 8. 复现方式

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./internal/service/ ./tests/integration/ ./internal/mcp/
go test ./tests/acceptance/ -v
go run ./cmd/server --config configs/config.example.toml
go run ./cmd/server --mcp-stdio --config configs/config.example.toml
go run ./cmd/server --config configs/config.example.toml --backup ./data/project.backup.db

# 真实 stdio 握手（保持 stdin 打开 2 秒）
( printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}'; sleep 2 ) \
  | go run ./cmd/server --mcp-stdio --config configs/config.example.toml
```
