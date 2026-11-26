# 多 Agent 项目协作管理中心（Project Center）
# TASK.md

## 1. 项目概述

### 1.1 项目名称

Project Center

### 1.2 项目目标

开发一套本地部署的多 AI Agent 协作管理系统，用于模拟软件开发团队的工作流程。

系统通过统一的中心服务，将不同 AI Agent、开发工具和测试工具组织起来，实现跨机器、跨模型、跨工具的协同开发。

系统需要支持：

- 项目管理
- 需求管理
- 架构设计管理
- Agent 注册和管理
- Agent 角色管理
- 任务创建、分配、领取和调度
- 任务依赖关系管理
- Agent 执行状态管理
- Agent 间消息通信
- Bug 管理
- 代码审查
- 白盒测试
- 黑盒测试
- 测试报告管理
- 质量验收
- 项目事件管理
- 外部 CLI 程序执行管理
- Git 仓库关联
- 项目文件和 Markdown 文档管理
- 多机器 Agent 接入

系统不仅需要管理代码开发，还必须管理实际运行、测试和质量验收过程。

特别注意：

代码编译成功、单元测试通过、静态检查没有错误，并不代表软件实际功能正常。

系统必须具备独立的测试和验收流程，避免开发 Agent 自己开发、自己检查、自己宣布完成。

### 1.3 基本设计原则

1. 使用 Go 作为主要开发语言。
2. 不使用 Python 实现服务端。
3. 不使用 Redis、RabbitMQ、Kafka 作为第一版的必要组件。
4. 使用 SQLite 保存结构化业务数据。
5. 使用 Git 管理代码和项目文档。
6. 使用 Markdown 保存需求、设计、任务说明、Bug 描述和测试报告。
7. 使用 HTTP API 作为系统的通用通信接口。
8. 使用 MCP 作为 AI Agent 的标准工具接入协议。
9. HTTP API 和 MCP 必须共用同一套业务逻辑。
10. 支持不同操作系统、不同机器上的 Agent 接入。
11. 各 Agent 不应该依赖其他 Agent 的私有对话历史。
12. 所有任务状态以中心数据库为准。
13. 所有重要操作必须有记录。
14. 系统必须具备异常恢复和重复请求处理能力。
15. 优先采用简单、稳定、容易维护的实现方式。

---

# 2. 整体架构

## 2.1 系统架构

系统采用中心化服务架构。

```text
                         Project Center
                               |
                         Go Server
                               |
              +----------------+----------------+
              |                |                |
          HTTP API          MCP Server       Event System
              |                |                |
              +----------------+----------------+
                               |
                         Service Layer
                               |
          +--------------------+--------------------+
          |                    |                    |
      Project Service      Task Service         Agent Service
          |                    |                    |
      Requirement           Scheduler             Message
          |                    |                    |
      Bug Service         Review Service        Test Service
          |                    |                    |
          +--------------------+--------------------+
                               |
                          Repository
                               |
                            SQLite
                               |
                   +-----------+-----------+
                   |                       |
                 Git                  File Storage
                   |                       |
              Source Code             Markdown
                                      Screenshots
                                      Logs
                                      Reports
```

外部 Agent：

```text
                   Project Center
                  HTTP / MCP Server
                         |
             +-----------+-----------+
             |           |           |
             |           |           |
          Hermes      Claude Code    Codex
             |           |           |
          PM Agent    DEV Agent    REVIEW Agent
             |           |           |
             +-----------+-----------+
                         |
                    QA Agent
                         |
                  BLACKBOX Agent
                         |
                  WHITEBOX Agent
```

Agent 可以运行在：

- Gentoo Linux
- 其他 Linux 发行版
- Windows
- 其他支持 HTTP 或 MCP 的环境

Agent 不需要运行在 Project Center 所在机器上。

## 2.2 通信方式

提供两种通信入口。

### HTTP API

主要供以下对象使用：

- 管理界面
- 自动化脚本
- Agent Adapter
- 外部程序
- 第三方集成
- 其他服务

建议使用 REST 风格 API。

### MCP Server

主要供 AI Agent 使用。

使用 MCP 标准协议提供：

- Tools
- Resources
- Prompts

MCP 使用 Go 官方 SDK 实现。

第一版支持：

- stdio
- Streamable HTTP

跨机器 Agent 优先使用 Streamable HTTP。

本地 Agent 可以使用 stdio。

注意：

MCP 不负责任务调度、数据库管理和事件持久化。

所有 MCP 工具最终必须调用内部 Service Layer。

---

# 3. 技术选型

第一版使用以下技术：

| 模块 | 技术 |
|---|---|
| 编程语言 | Go |
| HTTP 服务 | Go net/http |
| 路由 | Chi |
| MCP | 官方 Go MCP SDK |
| 数据库 | SQLite |
| SQLite 驱动 | modernc.org/sqlite |
| 数据访问 | database/sql |
| 数据库迁移 | golang-migrate 或轻量自定义迁移 |
| 日志 | log/slog |
| 配置文件 | TOML |
| 配置解析 | BurntSushi/toml 或同类成熟库 |
| WebSocket | 暂不作为第一版必要功能 |
| 认证 | API Token |
| 版本管理 | Git |
| 项目文档 | Markdown |
| 测试 | Go testing |

技术选择要求：

1. 优先使用 Go 标准库。
2. 第三方依赖必须有明确用途。
3. 不要为了使用框架而引入大量依赖。
4. 不要自行重复实现已有成熟协议。
5. MCP 必须使用官方 Go SDK。
6. SQLite 通过 Repository 层访问。
7. 不允许 HTTP Handler 直接编写 SQL。
8. 不允许 MCP Tool 直接编写 SQL。

如果所选 SDK 的接口与本任务书示例存在差异，以当前稳定版本的官方文档为准。

开发时应记录实际使用的 Go 版本和依赖版本。

---

# 4. 项目目录结构

采用模块化结构。

```text
project-center/
│
├── cmd/
│   └── server/
│       └── main.go
│
├── internal/
│   │
│   ├── api/
│   │   ├── router.go
│   │   ├── middleware/
│   │   ├── handlers/
│   │   └── dto/
│   │
│   ├── mcp/
│   │   ├── server.go
│   │   ├── tools/
│   │   ├── resources/
│   │   └── prompts/
│   │
│   ├── service/
│   │   ├── project.go
│   │   ├── requirement.go
│   │   ├── agent.go
│   │   ├── task.go
│   │   ├── scheduler.go
│   │   ├── message.go
│   │   ├── bug.go
│   │   ├── review.go
│   │   ├── test.go
│   │   ├── event.go
│   │   └── execution.go
│   │
│   ├── repository/
│   │   ├── project.go
│   │   ├── agent.go
│   │   ├── task.go
│   │   ├── bug.go
│   │   ├── event.go
│   │   └── execution.go
│   │
│   ├── database/
│   │   ├── database.go
│   │   └── migrations/
│   │
│   ├── executor/
│   │   ├── interface.go
│   │   ├── process.go
│   │   ├── claude.go
│   │   ├── codex.go
│   │   └── hermes.go
│   │
│   ├── event/
│   │   ├── dispatcher.go
│   │   └── processor.go
│   │
│   ├── storage/
│   │   ├── files.go
│   │   └── artifacts.go
│   │
│   ├── git/
│   │   └── repository.go
│   │
│   ├── auth/
│   │   └── token.go
│   │
│   ├── config/
│   │   └── config.go
│   │
│   └── model/
│       ├── project.go
│       ├── agent.go
│       ├── task.go
│       ├── bug.go
│       ├── message.go
│       ├── event.go
│       └── execution.go
│
├── configs/
│   └── config.example.toml
│
├── data/
│
├── logs/
│
├── storage/
│
├── scripts/
│
├── docs/
│   ├── ARCHITECTURE.md
│   ├── DATABASE.md
│   ├── API.md
│   ├── MCP.md
│   └── DEVELOPMENT.md
│
├── tests/
│   ├── integration/
│   └── acceptance/
│
├── go.mod
├── go.sum
├── Makefile
├── README.md
└── TASK.md
```

允许根据实际实现调整目录，但必须保持以下边界：

- api：HTTP 接口层。
- mcp：MCP 协议层。
- service：业务逻辑层。
- repository：数据访问层。
- database：数据库初始化和迁移。
- executor：外部 Agent 执行适配层。
- event：事件处理。
- storage：文件和测试附件管理。
- model：业务数据结构。

不要把所有代码堆积在 main.go 中。

---

# 5. 核心业务模块

## 5.1 Project Service

项目管理。

功能：

- 创建项目
- 修改项目
- 删除项目
- 查询项目
- 暂停项目
- 恢复项目
- 查询项目状态
- 关联 Git 仓库
- 设置项目工作目录
- 设置项目配置
- 管理项目成员 Agent

项目基本字段：

```text
id
name
description
status
repository_url
repository_path
working_directory
created_at
updated_at
```

项目状态：

```text
created
active
paused
completed
archived
```

## 5.2 Agent Service

管理所有参与协作的 Agent。

Agent 不等于某个模型。

一个 Agent 是一个具有明确职责、执行环境和能力的工作单元。

例如：

```text
HERMES-PM
CLAUDE-DEV
CODEX-REVIEW
QA-01
BLACKBOX-01
WHITEBOX-01
```

Agent 字段：

```text
id
name
role
description
runtime_type
endpoint
capabilities
status
last_seen_at
created_at
updated_at
```

Agent 角色：

```text
PM
BA
SA
DEV
CODE_REVIEW
WHITEBOX
BLACKBOX
QA
RELEASE
```

Agent 状态：

```text
offline
online
busy
disabled
error
```

要求：

1. 支持 Agent 注册。
2. 支持 Agent 心跳。
3. 支持 Agent 状态更新。
4. 支持 Agent 能力描述。
5. 支持一个项目配置多个 Agent。
6. 一个 Agent 可以参与多个项目。
7. 支持 Agent 启用和禁用。
8. 支持记录 Agent 最近一次活动时间。

Agent 在线状态不能仅依赖数据库中的旧状态。

需要通过心跳和超时判断在线状态。

## 5.3 Task Service

任务管理是整个系统的核心模块。

任务字段：

```text
id
project_id
parent_task_id
title
description
task_type
priority
status
assigned_agent_id
created_by
created_at
updated_at
started_at
completed_at
deadline
```

任务类型：

```text
REQUIREMENT
DESIGN
DEVELOPMENT
CODE_REVIEW
WHITEBOX_TEST
BLACKBOX_TEST
BUG_FIX
DOCUMENTATION
RELEASE
OTHER
```

任务优先级：

```text
low
normal
high
critical
```

任务状态：

```text
draft
pending
assigned
in_progress
blocked
submitted
reviewing
testing
completed
cancelled
failed
```

任务操作：

- 创建任务
- 修改任务
- 删除任务
- 分配任务
- 领取任务
- 主动释放任务
- 更新进度
- 提交结果
- 退回任务
- 取消任务
- 查询任务
- 查询 Agent 待办任务
- 查询项目任务
- 查询任务依赖

必须实现任务状态机。

不能允许任意状态直接跳转。

例如：

```text
pending
   |
   v
assigned
   |
   v
in_progress
   |
   v
submitted
   |
   v
reviewing
   |
   v
testing
   |
   v
completed
```

测试失败时：

```text
testing
   |
   v
failed
   |
   v
BUG_CREATED
   |
   v
BUG_FIX_TASK
   |
   v
in_progress
   |
   v
submitted
   |
   v
testing
```

实际状态流转应支持必要的退回、重试、取消和阻塞。

状态变更必须由 Task Service 统一验证。

### 任务依赖

支持任务依赖关系：

```text
TASK-001
    |
    v
TASK-002
    |
    v
TASK-003
```

TASK-002 必须等待 TASK-001 完成。

要求：

1. 创建依赖时检查循环依赖。
2. 任务领取时检查依赖是否满足。
3. 任务阻塞时记录原因。
4. 支持查询前置任务和后续任务。
5. 任务依赖状态变化时记录事件。

### 任务提交结果

Agent 提交结果时，至少需要支持：

```json
{
  "summary": "完成登录模块开发",
  "changed_files": [
    "src/login.go",
    "tests/login_test.go"
  ],
  "git_commit": "commit-hash",
  "test_results": [],
  "artifacts": [],
  "notes": "等待代码审查"
}
```

提交结果不等于任务完成。

任务完成必须经过相应的 Review、Test 或 Acceptance 流程。

## 5.4 Scheduler

负责任务分配和调度。

第一版实现基础调度能力：

- 查询待执行任务
- 根据 Agent 角色匹配任务
- 根据 Agent 能力匹配任务
- 检查任务依赖
- 检查 Agent 是否忙碌
- 检查项目是否允许执行
- 支持人工指定负责人
- 支持自动分配

第一版不实现复杂的 AI 智能调度算法。

调度规则应当可配置。

PM Agent 可以通过创建任务、指定负责人和查询待办任务来实现人工调度。

## 5.5 Message Service

提供 Agent 之间的持久化消息通信。

消息字段：

```text
id
project_id
sender_agent_id
receiver_agent_id
task_id
message_type
content
created_at
read_at
```

消息类型：

```text
TASK_ASSIGNMENT
TASK_NOTIFICATION
PROGRESS
QUESTION
ANSWER
REVIEW_FEEDBACK
BUG_NOTIFICATION
SYSTEM_NOTIFICATION
OTHER
```

支持：

- Agent 发送消息
- Agent 查询消息
- 查询未读消息
- 标记已读
- 按项目查询
- 按任务查询
- 按 Agent 查询

消息必须持久化。

不能只通过 Agent 的控制台输出进行通信。

## 5.6 Bug Service

Bug 管理。

Bug 字段：

```text
id
project_id
task_id
title
description
severity
priority
status
reporter_agent_id
assigned_agent_id
reproduction_steps
expected_result
actual_result
environment
created_at
updated_at
resolved_at
```

严重程度：

```text
blocker
critical
major
minor
trivial
```

Bug 状态：

```text
open
assigned
in_progress
fixed
retesting
verified
reopened
closed
```

支持：

- 创建 Bug
- 修改 Bug
- 分配 Bug
- 查询 Bug
- 记录复现步骤
- 记录预期结果
- 记录实际结果
- 上传截图
- 上传日志
- 关联任务
- 关联 Git commit
- 修复后重新测试
- 测试失败后重新打开 Bug

Bug 创建后，允许 Scheduler 或 PM 创建对应的修复任务。

## 5.7 Review Service

负责代码审查管理。

审查记录：

```text
id
project_id
task_id
reviewer_agent_id
status
commit_hash
summary
findings
created_at
updated_at
```

状态：

```text
pending
in_progress
approved
rejected
```

要求：

1. 审查必须关联具体 Git commit。
2. 审查意见必须持久化。
3. 审查失败时允许创建整改任务。
4. 审查通过不代表软件已经验收通过。
5. 不允许开发 Agent 自己充当最终审查批准者。

## 5.8 Test Service

管理测试计划和测试报告。

测试类型：

```text
UNIT
INTEGRATION
WHITEBOX
BLACKBOX
REGRESSION
ACCEPTANCE
```

测试报告字段：

```text
id
project_id
task_id
tester_agent_id
test_type
status
summary
environment
started_at
finished_at
created_at
```

状态：

```text
pending
running
passed
failed
blocked
```

测试报告必须支持附件：

- 截图
- 日志
- 测试数据
- 视频
- 其他文件

特别要求：

黑盒测试必须考虑真实使用场景。

例如 GUI 程序需要验证：

- 程序能否正常启动
- 窗口是否正常显示
- 中文是否乱码
- 输入法是否正常
- 键盘操作是否正确
- 鼠标操作是否正确
- 快捷键是否正常
- 文件保存是否正常
- 文件重新打开是否正常
- 窗口缩放是否正常
- 程序异常退出后能否恢复

不能只依赖单元测试判断功能正常。

## 5.9 Event Service

使用 SQLite 事件表实现第一版事件管理。

事件类型示例：

```text
PROJECT_CREATED
PROJECT_UPDATED

AGENT_REGISTERED
AGENT_ONLINE
AGENT_OFFLINE

TASK_CREATED
TASK_ASSIGNED
TASK_CLAIMED
TASK_STARTED
TASK_PROGRESS
TASK_SUBMITTED
TASK_COMPLETED
TASK_BLOCKED

REVIEW_STARTED
REVIEW_APPROVED
REVIEW_REJECTED

BUG_CREATED
BUG_ASSIGNED
BUG_FIXED
BUG_REOPENED

TEST_STARTED
TEST_PASSED
TEST_FAILED

EXECUTION_STARTED
EXECUTION_COMPLETED
EXECUTION_FAILED
```

事件字段：

```text
id
project_id
event_type
aggregate_type
aggregate_id
payload
created_at
processed_at
```

要求：

1. 重要业务状态变更和事件写入必须处于同一个数据库事务。
2. 支持事件查询。
3. 支持按项目过滤。
4. 支持按 Agent 过滤。
5. 支持按事件类型过滤。
6. 支持未处理事件查询。
7. 事件处理必须考虑重复执行。
8. 必须记录处理结果和失败原因。

第一版通过 HTTP 轮询获取事件。

后续再考虑 WebSocket 或消息队列。

不能把 MCP Notifications 当成持久化事件系统。

---

# 6. Agent Adapter / Executor

这是一个重要模块。

Project Center 不应该直接将 Claude Code、Codex、Hermes 的执行方式写死在任务管理逻辑中。

需要设计统一的执行适配接口。

## 6.1 Executor 接口

设计统一接口，例如：

```go
type Executor interface {
    Name() string

    Execute(
        ctx context.Context,
        req ExecutionRequest,
    ) (*ExecutionResult, error)

    Cancel(
        ctx context.Context,
        executionID string,
    ) error
}
```

具体参数根据实现调整。

## 6.2 支持的执行程序

第一版预留：

```text
Claude Code CLI
Codex CLI
Hermes CLI
Custom Command
```

不要求第一阶段就实现所有 CLI 的复杂适配。

先实现：

1. 通用外部进程执行器。
2. 自定义命令执行器。
3. Claude Code 适配器。
4. Codex 适配器。
5. Hermes 适配器。

具体 CLI 参数必须参考当前安装版本的官方帮助和文档，不允许凭空假设。

## 6.3 执行管理

执行记录：

```text
id
project_id
task_id
agent_id
executor_type
command
working_directory
status
started_at
finished_at
exit_code
stdout_path
stderr_path
error_message
```

执行状态：

```text
pending
starting
running
completed
failed
cancelled
timeout
```

要求：

- 支持启动外部进程。
- 支持工作目录配置。
- 支持环境变量配置。
- 支持标准输出捕获。
- 支持标准错误捕获。
- 支持退出码记录。
- 支持执行超时。
- 支持取消执行。
- 支持执行日志持久化。
- 支持查询执行状态。
- 支持进程异常退出后的状态恢复。

重要：

不能使用不受控制的无限制子进程。

必须具备上下文取消、超时控制和进程清理能力。

不要让 HTTP 请求连接生命周期直接决定长时间 Agent 任务的生命周期。

长时间执行应采用独立 Execution 记录和后台执行管理。

---

# 7. 数据库设计

使用 SQLite。

第一版至少建立以下表：

```text
projects
agents
project_agents

requirements
tasks
task_dependencies

messages

bugs
reviews
test_plans
test_reports

executions

events

artifacts

api_tokens

schema_migrations
```

要求：

1. 主键使用稳定且唯一的 ID。
2. 时间统一保存为 UTC。
3. 外部接口使用 ISO 8601 格式。
4. 合理建立索引。
5. 建立必要的外键。
6. 重要状态字段使用明确的枚举值。
7. 数据库操作使用事务。
8. 所有数据库访问经过 Repository。
9. 不允许业务逻辑直接操作数据库连接。
10. 提供数据库迁移机制。
11. 提供数据库备份功能。
12. 提供数据库健康检查。

SQLite 配置：

- 启用 WAL。
- 设置合理的 busy_timeout。
- 控制并发写入。
- 事务尽可能短。
- 避免长时间占用写锁。

第一版所有数据库读写由 Project Server 统一管理。

不要让不同机器上的 Agent 直接访问 SQLite 文件。

---

# 8. HTTP API 设计

统一 API 前缀：

```text
/api/v1
```

## 8.1 系统接口

```text
GET  /health
GET  /api/v1/system/info
GET  /api/v1/system/status
```

## 8.2 项目接口

```text
POST   /api/v1/projects
GET    /api/v1/projects
GET    /api/v1/projects/{id}
PUT    /api/v1/projects/{id}
DELETE /api/v1/projects/{id}

GET    /api/v1/projects/{id}/status
GET    /api/v1/projects/{id}/agents
GET    /api/v1/projects/{id}/tasks
GET    /api/v1/projects/{id}/bugs
GET    /api/v1/projects/{id}/events
```

## 8.3 Agent 接口

```text
POST /api/v1/agents
GET  /api/v1/agents
GET  /api/v1/agents/{id}
PUT  /api/v1/agents/{id}

POST /api/v1/agents/{id}/heartbeat
POST /api/v1/agents/{id}/status

GET  /api/v1/agents/{id}/tasks
GET  /api/v1/agents/{id}/messages
```

## 8.4 Task 接口

```text
POST /api/v1/tasks
GET  /api/v1/tasks
GET  /api/v1/tasks/{id}
PUT  /api/v1/tasks/{id}

POST /api/v1/tasks/{id}/assign
POST /api/v1/tasks/{id}/claim
POST /api/v1/tasks/{id}/release
POST /api/v1/tasks/{id}/start
POST /api/v1/tasks/{id}/progress
POST /api/v1/tasks/{id}/submit
POST /api/v1/tasks/{id}/approve
POST /api/v1/tasks/{id}/reject
POST /api/v1/tasks/{id}/cancel

GET /api/v1/tasks/{id}/dependencies
POST /api/v1/tasks/{id}/dependencies
```

## 8.5 Bug 接口

```text
POST /api/v1/bugs
GET  /api/v1/bugs
GET  /api/v1/bugs/{id}
PUT  /api/v1/bugs/{id}

POST /api/v1/bugs/{id}/assign
POST /api/v1/bugs/{id}/fix
POST /api/v1/bugs/{id}/verify
POST /api/v1/bugs/{id}/reopen
```

## 8.6 消息接口

```text
POST /api/v1/messages
GET  /api/v1/messages
GET  /api/v1/messages/unread
POST /api/v1/messages/{id}/read
```

## 8.7 测试接口

```text
POST /api/v1/tests/plans
GET  /api/v1/tests/plans

POST /api/v1/tests/reports
GET  /api/v1/tests/reports
GET  /api/v1/tests/reports/{id}
```

## 8.8 事件接口

```text
GET  /api/v1/events
GET  /api/v1/events/pending
POST /api/v1/events/{id}/ack
```

## 8.9 执行接口

```text
POST /api/v1/executions
GET  /api/v1/executions
GET  /api/v1/executions/{id}

POST /api/v1/executions/{id}/cancel
GET  /api/v1/executions/{id}/logs
```

以上接口是第一版的功能范围。

具体请求和响应结构必须统一定义。

所有错误返回统一格式：

```json
{
  "success": false,
  "error": {
    "code": "TASK_ALREADY_CLAIMED",
    "message": "任务已经被其他 Agent 领取"
  }
}
```

所有 API 必须具备参数验证。

对于可能重复提交的操作，需要考虑幂等性。

---

# 9. MCP Server 设计

MCP Server 与 HTTP API 共用 Service Layer。

建议 MCP 工具按功能分组。

## 9.1 Project Tools

```text
create_project
get_project
list_projects
get_project_status
```

## 9.2 Agent Tools

```text
register_agent
agent_heartbeat
get_agent_info
get_my_tasks
get_my_messages
```

## 9.3 Task Tools

```text
create_task
assign_task
claim_task
release_task
start_task
report_progress
submit_result
get_task
list_tasks
get_task_dependencies
```

## 9.4 Bug Tools

```text
create_bug
get_bug
list_bugs
assign_bug
report_bug_fixed
reopen_bug
```

## 9.5 Review Tools

```text
submit_review
get_review
```

## 9.6 Test Tools

```text
create_test_plan
submit_test_report
get_test_report
```

## 9.7 Event Tools

```text
get_project_events
get_pending_events
ack_event
```

## 9.8 MCP Resources

提供以下资源：

```text
project://{project_id}/overview
project://{project_id}/requirements
project://{project_id}/design
project://{project_id}/acceptance
project://{project_id}/roadmap

task://{task_id}
bug://{bug_id}
test-report://{report_id}
```

资源内容可以从 Markdown 文件或数据库中读取。

## 9.9 MCP Prompts

预留：

```text
analyze_requirements
design_architecture
implement_task
review_code
whitebox_test
blackbox_test
analyze_bug
acceptance_test
```

Prompt 只提供可复用的工作模板，不承担任务状态管理。

---

# 10. 文件与 Git 管理

## 10.1 项目目录

每个项目拥有独立工作目录。

示例：

```text
projects/
│
└── my-project/
    │
    ├── .git/
    │
    ├── CLAUDE.md
    ├── AGENTS.md
    │
    ├── project/
    │   ├── PROJECT.md
    │   ├── REQUIREMENTS.md
    │   ├── ACCEPTANCE.md
    │   ├── DESIGN.md
    │   ├── ROADMAP.md
    │   │
    │   ├── tasks/
    │   ├── bugs/
    │   ├── tests/
    │   ├── reports/
    │   └── decisions/
    │
    ├── src/
    └── tests/
```

## 10.2 文件管理原则

Markdown 用于：

- 需求文档
- 架构设计
- 详细任务说明
- Bug 复现说明
- 测试计划
- 测试报告
- 技术决策记录

SQLite 用于：

- 任务状态
- Agent 状态
- Bug 状态
- 执行状态
- 审查状态
- 测试状态
- 消息状态
- 事件状态

不要同时把 SQLite 和 Markdown 作为任务状态的两个事实来源。

## 10.3 Git 管理

系统需要支持：

- 查询 Git 仓库状态
- 查询当前分支
- 查询最近 commit
- 记录任务对应 commit
- 查询文件变更
- 检查工作目录
- 关联 Git commit 与任务
- 关联 Git commit 与 Bug

第一版不要求自动管理复杂分支策略。

但需要为后续支持以下工作流预留扩展：

```text
main
  |
  +-- feature/task-001
  |
  +-- feature/task-002
  |
  +-- bugfix/bug-001
```

禁止多个 Agent 在没有工作区隔离策略的情况下，同时修改同一个工作目录。

---

# 11. 安全设计

服务默认仅在可信局域网使用，但仍然必须有基本安全机制。

要求：

1. HTTP API 使用 Bearer Token 认证。
2. 支持多个 API Token。
3. Token 可以关联 Agent。
4. Token 可以关联项目权限。
5. 支持 Token 禁用。
6. 日志中禁止输出完整 Token。
7. 文件访问必须限制在配置的项目目录内。
8. 防止路径穿越。
9. 不允许任意访问系统文件。
10. 外部命令执行必须使用明确的工作目录和允许列表。
11. 不允许通过 API 任意执行 Shell 命令。
12. 删除项目、删除数据等高风险操作需要权限检查。
13. 所有重要操作记录审计日志。

Agent 的权限至少分为：

```text
PROJECT_READ
PROJECT_WRITE

TASK_READ
TASK_CREATE
TASK_UPDATE
TASK_ASSIGN
TASK_APPROVE

BUG_READ
BUG_CREATE
BUG_UPDATE

TEST_READ
TEST_SUBMIT

EXECUTION_CREATE
EXECUTION_CANCEL
```

第一版可以先采用简单的角色权限和项目权限组合。

---

# 12. 配置文件

使用 TOML。

示例：

```toml
[server]
host = "0.0.0.0"
port = 8090
read_timeout = 30
write_timeout = 30
idle_timeout = 120

[database]
driver = "sqlite"
path = "./data/project.db"
wal = true
busy_timeout = 5000

[storage]
root = "./storage"
projects = "./projects"
logs = "./logs"

[auth]
enabled = true

[mcp]
enabled = true
streamable_http = true
stdio = true

[executor]
enabled = true
default_timeout = 3600
max_concurrent = 2

[logging]
level = "info"
format = "text"
```

要求：

- 支持命令行指定配置文件。
- 支持环境变量覆盖。
- 支持配置校验。
- 不允许将真实 API Token 提交到 Git。
- 提供 config.example.toml。

---

# 13. 日志和监控

日志使用 Go slog。

至少记录：

- 服务启动和关闭
- HTTP 请求
- API 认证失败
- Agent 注册
- Agent 心跳
- 任务创建
- 任务状态变化
- 任务分配
- Bug 创建
- 测试报告提交
- MCP 工具调用
- 外部进程启动和结束
- 执行异常
- 数据库错误

日志必须包含必要的关联 ID：

```text
request_id
project_id
task_id
agent_id
execution_id
```

敏感信息必须脱敏。

提供：

```text
GET /health
GET /api/v1/system/status
```

用于检查服务运行状态。

---

# 14. 开发阶段划分

必须分阶段实施。

不要一次性生成所有代码后不进行测试。

每个阶段完成后必须编译、运行和测试。

## Phase 1：项目基础框架

完成：

- Go 项目初始化
- 目录结构
- 配置文件读取
- 日志系统
- SQLite 初始化
- 数据库迁移
- HTTP Server
- Chi 路由
- Health API
- 统一错误处理
- 统一响应格式

验收：

1. 可以正常编译。
2. 可以正常启动。
3. 可以读取 TOML 配置。
4. 可以创建 SQLite 数据库。
5. Health API 正常返回。
6. 服务正常关闭。
7. 基础单元测试通过。

## Phase 2：核心业务模块

完成：

- Project Service
- Agent Service
- Task Service
- Task 状态机
- Task Dependencies
- Message Service
- Bug Service
- Event Service
- Repository 层

验收：

1. 可以创建项目。
2. 可以注册 Agent。
3. 可以创建任务。
4. 可以分配任务。
5. 可以领取任务。
6. 不允许两个 Agent 同时领取同一个任务。
7. 可以更新进度。
8. 可以提交任务结果。
9. 可以创建 Bug。
10. 可以查询项目状态。
11. 重要操作可以查询事件记录。
12. 数据库并发测试通过。

## Phase 3：HTTP API 完整实现

完成第 8 章中的 HTTP API。

验收：

1. 所有接口具备明确的请求和响应结构。
2. 参数验证正常。
3. 认证正常。
4. 权限控制正常。
5. 错误返回统一。
6. API 文档完整。
7. 集成测试通过。

提供 OpenAPI 文档，便于其他程序接入。

## Phase 4：MCP Server

完成：

- MCP Server
- MCP Tools
- MCP Resources
- MCP Prompts
- stdio 传输
- Streamable HTTP 传输

验收：

1. MCP Client 可以连接。
2. 可以发现所有已注册 Tools。
3. 可以正确读取工具参数结构。
4. 可以调用 create_task。
5. 可以调用 claim_task。
6. 可以调用 report_progress。
7. 可以调用 submit_result。
8. 可以创建 Bug。
9. 可以读取项目资源。
10. MCP 与 HTTP 返回的数据一致。
11. MCP 不存在独立的业务逻辑副本。

## Phase 5：Agent Adapter

完成：

- Executor 接口
- 通用进程执行器
- Claude Code Adapter
- Codex Adapter
- Hermes Adapter
- 超时处理
- 取消处理
- 输出捕获
- 执行状态管理

验收：

1. 可以执行一个普通测试程序。
2. 可以获取标准输出。
3. 可以获取标准错误。
4. 可以获取退出码。
5. 可以取消执行。
6. 可以处理超时。
7. 进程异常退出后状态正确。
8. 不会遗留失控子进程。
9. 执行记录可以持久化。

注意：

不要在这一阶段擅自假设各 CLI 的命令行参数。

需要根据实际安装版本进行验证。

## Phase 6：测试和质量管理

完成：

- Review Service
- Test Service
- Test Report
- Artifact 管理
- Bug 与测试关联
- Bug 修复和重新测试流程
- Acceptance 流程

验收：

1. 可以提交代码审查结果。
2. 可以记录审查意见。
3. 可以提交测试报告。
4. 可以上传截图和日志。
5. 测试失败可以创建 Bug。
6. Bug 修复后可以重新测试。
7. 测试通过后可以更新验收状态。
8. 开发 Agent 无法直接绕过验收流程。

## Phase 7：完整协作流程测试

使用模拟 Agent 验证完整流程：

```text
PM 创建项目
    |
    v
PM 创建开发任务
    |
    v
DEV 领取任务
    |
    v
DEV 提交结果
    |
    v
REVIEW 进行代码审查
    |
    v
REVIEW 通过
    |
    v
QA 获取测试任务
    |
    v
QA 运行测试
    |
    +---- 失败
    |       |
    |       v
    |    创建 Bug
    |       |
    |       v
    |    分配修复任务
    |       |
    |       v
    |    DEV 修复
    |       |
    |       v
    |    QA 重新测试
    |
    +---- 通过
            |
            v
       最终验收
            |
            v
        项目完成
```

必须通过实际 HTTP API 和 MCP 调用验证，而不是只测试内部 Service 函数。

---

# 15. 第一版明确不做的功能

为了避免项目范围失控，以下功能不作为第一版交付要求：

1. Web 管理界面。
2. 复杂可视化任务看板。
3. Redis。
4. RabbitMQ。
5. Kafka。
6. 分布式数据库。
7. Kubernetes 部署。
8. 自动 AI 模型选择。
9. 复杂的智能任务调度算法。
10. 多租户 SaaS。
11. 复杂组织架构和计费系统。
12. 大规模分布式文件存储。

但代码结构必须保留后续扩展能力。

---

# 16. 系统验收标准

最终交付必须满足以下条件。

### 基础能力

- Go 项目可以独立编译。
- 可以在 Linux 上运行。
- 不依赖 Python。
- 不依赖 Redis。
- 不依赖 RabbitMQ。
- 数据可以持久化。
- 服务重启后任务状态不丢失。

### 通信能力

- HTTP API 正常。
- MCP Server 正常。
- stdio 模式正常。
- Streamable HTTP 模式正常。
- 支持跨机器 Agent 连接。
- 支持 Token 认证。

### 协作能力

- 多 Agent 注册。
- 多 Agent 领取任务。
- 任务分配和状态管理。
- Agent 消息通信。
- 任务依赖管理。
- Bug 管理。
- 代码审查。
- 测试报告。
- 质量验收。

### 稳定性

- 并发领取任务不会重复分配。
- 数据库事务正确。
- 事件不会因为业务操作成功而丢失。
- 重复请求不会造成错误状态。
- Agent 异常退出不会导致整个服务崩溃。
- 长时间执行可以管理。
- 服务可以正常关闭。

### 文档

必须提供：

```text
README.md
ARCHITECTURE.md
DATABASE.md
API.md
MCP.md
DEVELOPMENT.md
```

文档必须与实际实现保持一致。

---

# 17. Claude Code 执行要求

你现在是本项目的主要开发工程师。

请严格按照以下要求执行。

## 17.1 开发原则

1. 先检查当前工作目录。
2. 如果已经存在项目代码，先分析现有结构，不要直接覆盖。
3. 如果是空目录，初始化 Go 项目。
4. 先阅读本 TASK.md。
5. 先建立整体架构。
6. 再分阶段实现。
7. 不要一次性生成大量未经验证的代码。
8. 每完成一个 Phase 都必须执行编译和测试。
9. 遇到技术选型问题，优先查询官方文档。
10. 不允许为了快速完成而省略核心功能。
11. 不允许用伪代码冒充已实现功能。
12. 不允许只生成 Markdown 文档而不编写实际代码。
13. 不允许通过删除测试、跳过测试或放宽验收标准来让测试通过。
14. 不允许擅自改变本任务书确定的核心技术路线。

## 17.2 进度管理

在项目目录中维护：

```text
DEVELOPMENT_STATUS.md
```

记录：

- 当前开发阶段
- 已完成模块
- 未完成模块
- 当前问题
- 测试结果
- 下一步计划
- 已知技术风险

每完成一个阶段更新一次。

如果发现任务书存在不合理的技术要求：

1. 先说明问题。
2. 分析影响。
3. 提出解决方案。
4. 不要未经说明直接改变架构。

## 17.3 Git 管理

建议使用 Git 管理项目。

每个 Phase 完成并通过测试后，形成独立 commit。

Commit 示例：

```text
feat: initialize project server
feat: implement project and agent services
feat: implement task management
feat: implement HTTP API
feat: add MCP server
feat: implement agent executor
feat: implement QA workflow
test: add integration and acceptance tests
```

不要把数据库运行数据、Token、敏感配置提交到 Git。

## 17.4 实际测试要求

必须实际启动服务进行测试。

不能只使用静态代码检查。

必须至少完成：

1. 启动 Go Server。
2. 使用 curl 调用 HTTP API。
3. 创建项目。
4. 注册 Agent。
5. 创建任务。
6. 领取任务。
7. 提交任务。
8. 创建 Bug。
9. 查询事件。
10. 使用真实 MCP Client 验证 MCP 工具。
11. 验证跨机器 HTTP 访问。
12. 验证服务重启后的数据恢复。

对于尚未接入的外部 Agent CLI，可以先使用模拟执行程序验证 Executor。

## 17.5 最终交付

完成后提供：

1. 完整 Go 源代码。
2. 可编译的服务端程序。
3. 数据库迁移文件。
4. 配置示例。
5. HTTP API 文档。
6. MCP 接入文档。
7. 启动和部署说明。
8. 测试报告。
9. DEVELOPMENT_STATUS.md。
10. 已知问题清单。

最终必须明确区分：

- 已完成
- 部分完成
- 尚未实现
- 已测试通过
- 未经过实际测试

不能将未经实际验证的功能标记为完成。

---

# 18. 第一项具体执行任务

现在开始执行 Phase 1。

不要直接实现所有模块。

首先：

1. 检查当前目录。
2. 检查 Go 环境和版本。
3. 创建项目基础结构。
4. 初始化 go.mod。
5. 确定依赖版本。
6. 实现 TOML 配置读取。
7. 实现 slog 日志。
8. 实现 SQLite 初始化。
9. 实现数据库迁移机制。
10. 实现 Chi HTTP 路由。
11. 实现 Health API。
12. 编写单元测试。
13. 实际编译并启动服务。
14. 使用 curl 验证接口。
15. 更新 DEVELOPMENT_STATUS.md。

完成 Phase 1 后，再进入 Phase 2。

不要在 Phase 1 中提前堆积大量未实现的业务代码。

**最终目标是构建一个真正可以运行、可以接入多个 AI Agent、可以管理完整软件开发生命周期的 Project Center，而不是只完成一个 HTTP API 示例程序。**
