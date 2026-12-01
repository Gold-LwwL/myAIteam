# 数据库设计

Project Center 使用 SQLite 存储结构化业务数据，通过 Repository 层访问。初始表在 `internal/database/migrations/0001_init.sql` 中定义；`0002_execution_task_event_extension.sql` 增加了任务进度、Execution 角色/来源以及事件的 Actor 与 Dispatcher 消费字段。

## 连接与并发

- 驱动：`modernc.org/sqlite`（纯 Go 实现）。
- 连接参数：WAL 模式、`busy_timeout`（毫秒）、开启外键。
- 连接池：`SetMaxOpenConns(1)`，保证并发写入串行化，避免 SQLITE_BUSY 与写锁竞争；事务尽量短。
- 所有数据库读写由 Project Server 统一管理，远程 Agent 不直接访问 SQLite 文件。
- 时间统一保存为 UTC 文本（RFC 3339）。

## 表清单

| 表 | 说明 |
|---|---|
| projects | 项目 |
| agents | Agent |
| project_agents | Agent 与项目关联 |
| requirements | 需求 |
| tasks | 任务（状态机字段 status） |
| task_dependencies | 任务依赖（task_id 依赖 depends_on_task_id） |
| messages | Agent 间消息 |
| bugs | Bug |
| reviews | 代码审查（Phase 6） |
| test_plans | 测试计划 |
| test_reports | 测试报告 |
| artifacts | 测试/任务/Bug 附件 |
| api_tokens | API Token（仅存储 SHA-256 哈希） |
| events | 事件（payload JSON，processed_at 标记处理） |
| executions | 外部执行记录 |
| schema_migrations | 迁移记录 |

## 关键字段

### tasks

| 字段 | 说明 |
|---|---|
| id | 主键（uuid v4） |
| project_id | 所属项目（外键） |
| parent_task_id | 父任务（可空） |
| task_type | DEVELOPMENT/REQUIREMENT/... 枚举 |
| priority | low/normal/high/critical |
| status | 状态机字段（见 ARCHITECTURE.md） |
| progress | 当前进度百分比（0–100，持久化） |
| assigned_agent_id | 分配/领取的 Agent |
| assigned_role / assigned_at | 分配时的 Agent 角色与时间 |
| acceptance_criteria | 任务的验收标准 |
| started_at / completed_at / deadline | 时间戳 |

### task_dependencies

- `task_id` 依赖 `depends_on_task_id`。
- 唯一约束 (task_id, depends_on_task_id)。
- Service 层创建时检查循环依赖，领取时检查依赖完成。

### events

- `payload` 存 JSON 字符串。
- `processed_at` 为 NULL 表示未处理；`POST /events/{id}/ack` 幂等。
- `task_id` / `execution_id` / `agent_id`：事件关联的任务、执行与 Agent。
- `actor_type`（system/agent/user）与 `actor_id`：事件发起者。
- `dispatch_status`（pending/processing/completed/failed）、`dispatch_attempts`、`dispatch_started_at`：Dispatcher 消费状态，用于去重、重试与重启恢复。

### executions

- `task_id` / `project_id` / `agent_id` / `agent_role`：执行关联。
- `origin`：`dispatcher`（任务自动触发）或 `manual`（Execution API 手动触发）。
- `status`：pending/running/completed/failed/timeout/cancelled（`completed` 对应文档中的 succeeded）。
- `stdout_path` / `stderr_path` / `exit_code` / `error_message`：输出与结果。
- 同一 Task 允许多次 Execution，历史记录完整保留，不覆盖。

### api_tokens

- `token_hash` 为 token 的 SHA-256 十六进制；`token_prefix` 仅用于展示。
- `enabled` 控制禁用；`permissions` 为逗号分隔的权限列表。

## 迁移机制

- 迁移文件目录：`internal/database/migrations/*.sql`。
- 迁移执行：`internal/database/database.go:Migrate`，按文件名顺序在事务中执行，并写入 `schema_migrations`。
- 幂等：`schema_migrations.filename` 唯一约束；重复执行迁移不会重复应用。

## 备份与恢复（第一版）

- 备份：复制 SQLite 文件（WAL 模式下需 checkpoint）。后续可提供 `VACUUM INTO` 备份脚本。
- 恢复：直接替换数据库文件，然后启动服务执行迁移（若需要）。
