# myAIteam 下一阶段开发任务
# Manual Agent Integration + Web Admin Console

## 一、任务目标

当前项目已经具备 Go 后端、SQLite 持久化、HTTP API、MCP Server、Agent 管理、任务管理、消息、Scheduler、Executor 和 Dispatcher 等基础能力。

现在进入下一阶段：

**实现手动启动的外部 Agent 接入 Project Center，并提供一个完整的 Web 管理界面。**

最终目标是：

我可以分别在终端中手动启动 Hermes、Claude Code、Codex，或者其他支持 MCP 的 Agent。

这些 Agent 通过 MCP Streamable HTTP 主动连接 myAIteam，不需要 myAIteam 启动它们，也不需要 myAIteam 控制它们的终端进程。

所有 Agent 共享同一个 Project Center：

- 共享项目。
- 共享任务。
- 共享任务上下文。
- 共享消息。
- 共享事件。
- 共享角色定义。
- 共享执行结果。
- 由中心数据库统一记录任务状态。

同时，我需要通过浏览器访问管理界面，查看和管理当前项目、任务、Agent、角色以及它们的配置。

这次任务的交付重点是：

1. 手动 Agent 接入。
2. Agent 身份认证和权限绑定。
3. Agent 之间的消息通信。
4. 任务领取、执行进度和结果回传。
5. Web 管理控制台。
6. Agent 和角色配置管理。
7. 完整端到端验收。

本阶段暂不实现自动启动 Agent。

---

## 二、开始工作前必须完成的检查

先检查当前仓库，不允许直接假定文档描述和代码实现完全一致。

执行：

```bash
git status -sb
git log -5 --oneline
go version
```

检查：

- README.md
- TASK.md
- DEVELOPMENT_STATUS.md
- ACCEPTANCE_REPORT.md
- docs/API.md
- docs/MCP.md
- docs/DATABASE.md
- internal/model/
- internal/repository/
- internal/service/
- internal/api/
- internal/mcp/
- internal/auth/
- internal/database/migrations/
- internal/executor/
- internal/event/

重点核对以下内容：

1. 当前 Agent 数据模型和 API。
2. 当前 API Token 的数据结构、签发、验证和权限。
3. MCP Server 的 HTTP Streamable Transport 实现。
4. MCP Tool 的注册与调用上下文。
5. Agent 心跳和状态更新逻辑。
6. Task 状态机和任务归属验证。
7. Message Service。
8. 当前 Dispatcher 是否会自动启动进程。
9. 数据库迁移机制。
10. 现有测试覆盖范围。

特别注意：

README.md、TASK.md 和 DEVELOPMENT_STATUS.md 可能存在过期或不一致内容。

以实际代码、测试结果和当前数据库结构为准。

保留用户现有的未提交修改。不要执行 git reset、git clean 等可能破坏工作区的操作。

完成检查后，继续实施，不要仅输出分析报告，也不要因为发现文档冲突就停止工作。

---

## 三、总体架构

本阶段采用两种 Agent 运行模式，但只实现第一种的完整使用闭环。

### 1. Manual Agent（本阶段必须实现）

Agent 由用户手动启动。

例如：

```text
终端 1：Hermes
终端 2：Codex
终端 3：Claude Code
终端 4：其他 Agent
```

它们主动连接：

```text
http://127.0.0.1:8090/api/v1/mcp
```

架构：

```text
                    Project Center
                          |
                +---------+---------+
                |                   |
             Web UI             MCP Server
                |                   |
             HTTP API        Streamable HTTP
                |                   |
                +---------+---------+
                          |
                     Service Layer
                          |
       +------------------+------------------+
       |                  |                  |
   Agent Service      Task Service      Message Service
       |                  |                  |
       +------------------+------------------+
                          |
                      SQLite
                          |
       +------------------+------------------+
       |                  |                  |
     Hermes             Codex          Claude Code
     Manual             Manual              Manual
```

要求：

- Agent 主动连接服务器。
- 每个 Agent 有独立身份。
- 每个 Agent 使用独立 Token。
- Token 与 Agent ID 绑定。
- Agent 不需要手动传递自己的 Agent ID。
- 所有任务与消息都以中心数据库为准。
- Agent 可以断开连接后重新连接。
- 服务重启后任务和消息状态不丢失。

### 2. Managed Agent（本阶段暂不实现）

由 Dispatcher 通过 Executor 启动外部进程。

目前已有的 Executor、Dispatcher 代码不要随意删除或重构。

本阶段不要扩展自动启动功能，也不要让 Manual Agent 的任务流程调用自动进程启动接口。

两种模式必须保持边界：

```text
Manual Agent：
用户启动 → MCP 连接 → 拉取任务 → 执行 → 提交结果

Managed Agent：
中心服务 → Dispatcher → Executor → 启动进程
```

本阶段只验收 Manual Agent。

---

## 四、Agent 身份认证与绑定

这是本次最重要的后端工作。

### 4.1 Agent 专属 Token

目前不能仅依靠 Agent 自己传入 Agent ID 来确定身份。

必须实现：

```text
Agent
  |
  +---- Agent ID
  |
  +---- Role
  |
  +---- Runtime Type
  |
  +---- Capabilities
  |
  +---- API Token
```

要求：

1. 管理员可以为指定 Agent 签发专属 Token。
2. Token 与 Agent ID 在服务器端绑定。
3. Agent Token 只能代表其绑定的 Agent。
4. 管理员 Token 与 Agent Token 必须区分。
5. 支持撤销、禁用和重新签发。
6. 数据库只保存 Token 哈希，不保存明文。
7. 明文 Token 只在签发时返回一次。
8. 日志、事件、API 返回和 Web 页面不得意外泄漏 Token。
9. 管理界面不得把 Token 明文写入 localStorage。

优先复用现有 api_tokens 设计，使用数据库迁移扩展，不要额外建立一套互不兼容的认证体系。

### 4.2 身份从认证上下文获得

MCP Tool 应通过经过验证的认证上下文获得当前调用者身份。

建议建立统一的 Principal：

```go
type Principal struct {
    Type        string
    ID          string
    AgentID     string
    Role        string
    Permissions []string
}
```

具体结构以现有 Auth 实现为基础。

不能直接相信 MCP Tool 输入中的 agent_id。

应当改为：

```text
Authorization: Bearer AGENT_TOKEN
                |
                v
          Token 验证
                |
                v
          查找 Agent
                |
                v
          建立 Principal
                |
                v
          MCP Tool 获取当前身份
```

特别检查 Go MCP SDK 的请求上下文和 Streamable HTTP Transport：

- 确认 HTTP 认证上下文可以安全传递到 MCP Tool。
- 如果 SDK 存在会话上下文隔离问题，应设计安全的替代方案。
- 不允许仅依靠客户端声明的 agent_id 建立身份。
- 不允许不同 Agent 的 MCP Session 发生身份串用。

### 4.3 MCP Tool 调整

以下工具必须从认证上下文取得当前 Agent 身份：

```text
agent_heartbeat
get_agent_info
get_my_tasks
get_my_messages
claim_task
start_task
report_progress
submit_result
release_task
```

尤其注意：

原来类似：

```json
{
  "id": "agent-001"
}
```

或者：

```json
{
  "task_id": "task-001",
  "agent_id": "agent-001"
}
```

这种由调用者自己指定身份的方式，不能继续作为 Agent 身份认证依据。

改为：

```json
{
  "task_id": "task-001"
}
```

服务器自动确定当前 Agent。

对于 `assign_task`，需要区分：

- 管理员或具有 PM 权限的 Agent 可以指定任务负责人。
- 普通 DEV Agent 不能冒充其他 Agent。
- Agent 只能领取和操作符合权限要求的任务。
- 任务归属验证必须在 Service Layer 中完成，不能只在 MCP Tool 做参数检查。

同时确保现有 HTTP API 的管理权限没有被削弱。

---

## 五、Agent 消息通信

目前需要补齐 MCP 消息发送能力。

新增：

```text
send_message
```

建议输入：

```json
{
  "receiver_agent_id": "agent-002",
  "task_id": "task-001",
  "message_type": "QUESTION",
  "content": "请确认这个接口的设计是否符合需求。"
}
```

发送者身份必须从 Principal 获取：

```text
sender_agent_id = current_principal.agent_id
```

不能由调用者任意指定 sender_agent_id。

支持：

- Agent → Agent
- Agent → PM
- PM → Agent
- Agent → 项目消息（如果现有模型支持）
- 与 Task 关联的消息。
- 消息持久化。
- 未读消息查询。
- 已读状态更新。

继续复用现有 Message Service 和数据库结构。

不要在 MCP 层另外建立一套消息数据库。

---

## 六、Agent 在线状态

完善手动连接 Agent 的在线状态机制。

Agent 成功连接并完成身份认证后，可以发送：

```text
agent_heartbeat
```

在线状态需要结合心跳和超时计算。

建议状态：

```text
offline
online
busy
disabled
error
```

规则：

- 未连接或心跳超时：offline。
- 正常连接且没有执行任务：online。
- 正在执行任务：busy。
- 管理员禁用：disabled。
- 出现持续执行异常：error。

心跳超时应可配置。

不能只依赖数据库中原来保存的 online 字符串判断 Agent 是否在线。

建议区分：

```text
Persistent Agent Status
Runtime Presence
```

避免一个旧的 online 状态在 Agent 已经退出后一直保留。

管理界面中需要显示：

- Agent 名称。
- Agent ID。
- 角色。
- 运行时类型。
- 能力。
- 当前状态。
- 最后心跳时间。
- 当前任务。
- 所属项目。
- Token 是否有效。

---

## 七、角色配置管理

当前项目的 Agent Role 不能只停留在一个普通字符串。

需要建立可管理的角色配置。

至少支持以下内置角色：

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

每个角色至少应具有：

```text
role_id
role_key
display_name
description
responsibilities
capabilities
allowed_task_types
allowed_operations
system_instructions
enabled
created_at
updated_at
```

具体字段可以根据实际数据库设计调整。

要求：

1. 提供默认角色数据。
2. 支持查看角色配置。
3. 支持修改角色职责和描述。
4. 支持配置角色允许处理的任务类型。
5. 支持配置允许执行的操作。
6. 支持维护角色指导说明（system_instructions）。
7. Agent 可以绑定一个角色。
8. 角色配置修改后，已有 Agent 的角色关联必须正确处理。

角色指导说明用于管理和人工配置，不代表服务器可以直接修改一个已经手动启动的 Agent 的私有系统提示词。

Web UI 应提供查看和复制指导说明的功能。

后续 Agent Bridge 可以负责自动注入提示词，本阶段不做。

角色权限必须在服务端检查，不能单纯依靠 Prompt 约束。

---

## 八、手动 Agent 的任务协作流程

必须完整跑通以下闭环。

```text
管理员打开 Web UI
       |
       v
创建 Project
       |
       v
创建角色配置
       |
       v
创建 Agent
       |
       v
为 Agent 签发专属 Token
       |
       v
复制 MCP 连接配置
       |
       v
用户手动启动 Agent
       |
       v
Agent 连接 MCP Server
       |
       v
服务器识别 Agent 身份
       |
       v
Agent 发送 Heartbeat
       |
       v
Web UI 显示 Agent Online
       |
       v
PM 创建任务并分配负责人
       |
       v
DEV 调用 get_my_tasks
       |
       v
DEV 获取任务上下文
       |
       v
DEV claim_task
       |
       v
DEV start_task
       |
       v
DEV report_progress
       |
       v
DEV submit_result
       |
       v
服务器持久化任务结果和事件
       |
       v
Review Agent 查询提交结果
       |
       v
QA Agent 执行测试
       |
       v
完成或创建 Bug
```

需要确保：

- Agent 只能获取自己有权限查看的内容。
- 任务状态变化经过 Task Service 验证。
- 任务提交结果不直接等于任务完成。
- Review、Test、Acceptance 的已有流程继续有效。
- Agent 的任务执行记录能够与 Agent ID 对应。
- Agent 消息能够关联任务。
- 中心服务重启后能够恢复数据。
- Agent 重新连接后能够继续工作。

如果当前工具集缺少某个必要能力，可以补充 MCP Tool，但必须复用已有 Service Layer。

---

## 九、Web 管理控制台

这是本次新增的正式功能，不再把 Web 管理界面视为不在第一版范围内。

### 9.1 技术要求

后端继续使用：

```text
Go
Chi
SQLite
database/sql
HTML
CSS
JavaScript
```

优先使用：

- Go `html/template`。
- `embed.FS`。
- 原生 JavaScript。
- 原生 CSS。
- 现有 HTTP API 和 Service Layer。

尽量避免引入独立 Node.js 后端或 Python 服务。

不需要为了一个管理界面增加复杂的前端构建系统。

管理界面应与 Go Server 一起启动：

```text
http://127.0.0.1:8090/admin
```

不要再启动一个独立的服务端口。

### 9.2 页面结构

建议侧边栏：

```text
Project Center
│
├── Dashboard
│
├── Projects
│
├── Tasks
│
├── Agents
│
├── Roles
│
├── Messages
│
├── Events
│
├── Executions
│
└── Settings
```

### 9.3 Dashboard

首页显示：

- 项目总数。
- 任务总数。
- 待处理任务。
- 执行中任务。
- 已完成任务。
- 失败任务。
- 在线 Agent 数量。
- 忙碌 Agent 数量。
- 离线 Agent 数量。
- 最近事件。
- 最近任务变化。
- 最近 Agent 活动。

数据必须来自真实服务端数据，不允许用前端虚构的固定数字。

### 9.4 Tasks 页面

提供任务管理视图。

必须显示：

```text
Task ID
Project
Title
Task Type
Priority
Status
Assigned Agent
Assigned Role
Progress
Created At
Updated At
Deadline
```

支持：

- 按项目过滤。
- 按任务状态过滤。
- 按优先级过滤。
- 按负责人过滤。
- 按角色过滤。
- 搜索任务。
- 查看任务详情。
- 查看依赖关系。
- 查看任务上下文。
- 查看执行历史。
- 查看任务结果。
- 创建任务。
- 分配任务。
- 修改允许修改的任务属性。

不要在 Handler 或前端直接修改数据库状态。

任务状态变更必须调用已有 Task Service。

### 9.5 Agents 页面

需要有 Agent 列表和详情。

Agent 列表至少显示：

```text
Name
Agent ID
Role
Runtime Type
Model / Provider（如果有配置）
Status
Last Seen
Current Task
Project
Capabilities
```

Agent 详情页显示：

- 基本信息。
- 角色配置。
- 运行时配置。
- 能力。
- 参与项目。
- 当前任务。
- 历史任务。
- 消息记录。
- 最近活动。
- Token 状态。
- MCP 接入地址。
- MCP 连接配置说明。

管理功能：

- 创建 Agent。
- 修改 Agent。
- 绑定角色。
- 配置能力。
- 启用/禁用。
- 签发 Token。
- 撤销 Token。
- 重新签发 Token。

签发 Token 后提供一次性复制功能。

连接配置中不得暴露其他 Agent 的 Token。

### 9.6 Roles 页面

显示所有角色：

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

每个角色可以查看和编辑：

- 名称。
- 描述。
- 工作职责。
- 能力要求。
- 可处理任务类型。
- 权限。
- System Instructions。

提供复制指导说明的按钮。

角色与 Agent 必须是两个不同的概念：

```text
Role = 岗位职责和权限配置

Agent = 具体执行工作的 AI 实例
```

例如：

```text
Agent: Hermes-PM
Role: PM

Agent: Codex-DEV
Role: DEV

Agent: Claude-REVIEW
Role: CODE_REVIEW
```

多个 Agent 可以使用相同 Role。

### 9.7 Messages 页面

显示：

- 消息发送者。
- 消息接收者。
- 所属项目。
- 关联任务。
- 消息类型。
- 消息内容。
- 发送时间。
- 已读状态。

可以按 Agent、项目和任务过滤。

### 9.8 Events 页面

显示系统事件时间线。

至少支持：

- Project 创建和修改。
- Agent 注册、上线、离线。
- Task 创建和分配。
- Task 领取、开始、进度更新。
- Task 提交、完成、失败。
- 消息发送。
- Review。
- Test。
- Bug。

### 9.9 Settings 页面

显示系统信息：

- 服务版本。
- 服务启动时间。
- 数据库状态。
- API 地址。
- MCP 地址。
- 心跳超时配置。
- 已签发 Token 数量。
- 当前系统运行状态。

不要直接展示敏感配置。

---

## 十、Web UI 身份认证和安全

管理界面不能因为是本地服务就完全不做认证。

要求：

1. 使用已有 API Token 体系。
2. 管理员必须使用具有管理权限的 Token 登录。
3. Agent Token 不能进入管理界面。
4. 管理页面和管理 API 都需要权限保护。
5. 优先使用短期服务端 Session 和 HttpOnly Cookie。
6. Cookie 设置适当的 SameSite 和过期时间。
7. 对状态修改、配置修改等请求做好 CSRF 防护。
8. 不把明文 Token 放入 localStorage。
9. 不记录 Token 明文。
10. 不允许通过 UI 查看其他 Agent 的原始 Token。
11. 表单输出必须正确转义，防止 XSS。
12. 不要开放不必要的 CORS。

本机 HTTP 部署也需要能正常使用；Secure Cookie 的使用应结合实际 HTTPS 部署配置，不允许因此导致本机管理界面无法登录。

---

## 十一、数据库与迁移

本次可能新增：

- Agent Token 绑定。
- Role Profile。
- Agent 配置扩展。
- 管理界面相关设置。
- 必要的事件字段。

必须使用现有数据库迁移机制。

要求：

- 增量迁移。
- 旧数据库升级不丢数据。
- 已存在的 Agent 和 Task 不受影响。
- 默认角色数据可重复初始化，不产生重复记录。
- Token 只保存哈希。
- 迁移失败时返回明确错误。
- 不允许删除旧数据库重新建库来绕过迁移问题。

完成迁移后用已有数据库和全新数据库分别测试。

---

## 十二、MCP 连接配置文档

新增：

```text
docs/MANUAL_AGENT_SETUP.md
```

说明如何连接：

1. Hermes。
2. Claude Code。
3. Codex。
4. 其他 Streamable HTTP MCP Client。

基础连接地址：

```text
http://127.0.0.1:8090/api/v1/mcp
```

每个 Agent 使用自己的专属 Token。

文档至少说明：

- 如何在管理界面创建 Agent。
- 如何签发 Token。
- 如何取得 MCP 地址。
- 如何配置客户端。
- 如何验证 MCP 连接。
- 如何查看 Agent 是否 Online。
- 如何获取自己的任务。
- 如何提交任务结果。
- 如何发送消息。
- 如何撤销 Token。
- 如何重新连接。

客户端配置必须依据对应客户端当前实际支持的 MCP 配置格式。

不要凭空假设 Hermes、Codex、Claude Code 的配置字段。

如果不同版本配置方式存在区别，应分别说明。

管理界面也应为 Agent 提供对应的连接说明。

---

## 十三、测试与验收

不能只保证编译通过。

### 13.1 基础测试

```bash
gofmt -w .
go build ./...
go test ./...
go test -race ./...
go vet ./...
```

如果项目已有 Makefile，也应执行现有的完整测试目标。

### 13.2 Token 和身份测试

至少测试：

- Admin Token 可以访问管理 API。
- Agent Token 可以连接 MCP。
- Agent Token 不能进入管理界面。
- Agent A 不能冒充 Agent B。
- Agent A 不能读取 Agent B 的私有消息。
- Agent A 不能操作 Agent B 未授权的任务。
- Token 撤销后连接请求失败。
- Token 明文不会出现在日志中。
- 不同 MCP Session 不会发生身份混淆。

### 13.3 MCP 测试

使用真实 MCP Client 和测试 Server 验证：

```text
initialize
tools/list
tools/call
```

验证以下工具：

```text
agent_heartbeat
get_my_tasks
get_my_messages
send_message
claim_task
start_task
report_progress
submit_result
get_task_context
```

### 13.4 Web UI 测试

至少验证：

- `/admin` 可以正常打开。
- 未认证用户无法查看管理数据。
- Admin 登录成功。
- Dashboard 数据正确。
- Tasks 列表正确。
- Agents 列表正确。
- Agent 详情页正确。
- Roles 配置正确。
- Token 签发和撤销正常。
- 页面修改数据后数据库真实更新。
- 刷新页面后数据仍然存在。

### 13.5 端到端验收

模拟以下场景：

```text
1. Admin 登录管理界面。

2. 创建项目 myAIteam-demo。

3. 创建 PM、DEV、CODE_REVIEW、QA 角色。

4. 创建四个 Agent：
   Hermes-PM
   Codex-DEV
   Claude-REVIEW
   Hermes-QA

5. 分别签发四个独立 Token。

6. 使用 MCP Client 模拟四个独立 Agent 连接。

7. 四个 Agent 分别发送心跳。

8. 管理界面能够显示四个 Agent Online。

9. PM 创建一个开发任务。

10. PM 把任务分配给 Codex-DEV。

11. Codex 查询自己的任务。

12. Codex 获取任务上下文。

13. Codex 领取任务并开始执行。

14. Codex 更新进度。

15. Codex 提交执行结果。

16. Claude-REVIEW 获取任务结果并提交 Review。

17. QA 获取任务并提交测试结果。

18. Agent 之间互相发送消息。

19. 管理界面实时或定期刷新后能够正确显示所有变化。

20. 重启 Project Center。

21. 确认任务、消息、Agent 配置和事件均能恢复。

22. 撤销 Codex-DEV 的 Token。

23. 确认 Codex-DEV 无法继续使用原 Token 访问 MCP。
```

这里使用测试 MCP Client 模拟 Agent 是允许的。

但必须区分：

- MCP 协议和服务端身份验证已经通过集成测试。
- 真实 Hermes、Codex、Claude Code 的 GUI/CLI 客户端联调是否通过。

没有在真实客户端测试过的内容，不得标记为已完成。

---

## 十四、开发实施顺序

按以下顺序实施，不要一次性无边界重构。

### Phase A：身份认证

完成：

- Agent Token 绑定。
- Principal。
- MCP 请求身份传递。
- Agent 专属权限。
- Token 撤销。
- 单元测试和集成测试。

### Phase B：手动 Agent MCP 工具

完成：

- Agent 心跳。
- 身份自动识别。
- get_my_tasks。
- get_my_messages。
- send_message。
- claim/start/progress/submit。
- 任务归属与角色权限验证。

### Phase C：角色配置

完成：

- Role Profile 数据模型。
- SQLite Migration。
- 默认角色初始化。
- 角色 CRUD。
- Agent 和角色绑定。
- 角色权限检查。

### Phase D：Web 管理界面

完成：

- Admin Session。
- Dashboard。
- Tasks。
- Agents。
- Roles。
- Messages。
- Events。
- Settings。
- Token 管理。
- Agent 连接配置展示。

### Phase E：集成验收

完成：

- MCP HTTP 集成测试。
- 身份隔离测试。
- 角色权限测试。
- Web UI 测试。
- 完整任务协作测试。
- 重启恢复测试。
- 文档更新。

每个阶段结束都要执行相关测试。

---

## 十五、严格禁止事项

1. 不要把项目改成 Python 后端。
2. 不要引入 Redis、RabbitMQ、Kafka。
3. 不要为了界面重写整个后端。
4. 不要让 HTTP API、MCP、Web UI 各自实现一套业务逻辑。
5. 不要让 MCP Tool 直接操作 SQL。
6. 不要让 Web Handler 直接操作 SQL。
7. 不要让客户端自己声明身份并绕过 Token 认证。
8. 不要让 Agent 伪造其他 Agent 的消息。
9. 不要允许普通 Agent 随意操作其他 Agent 的任务。
10. 不要自动启动 Hermes、Codex、Claude Code。
11. 不要把 Agent 的私有上下文当作共享数据库。
12. 不要把角色 Prompt 当作权限控制。
13. 不要为了测试而删除真实数据库。
14. 不要未经迁移就修改现有数据库结构。
15. 不要只写文档而不实现功能。
16. 不要只写 Mock 测试而不测试真实 MCP 协议。
17. 不要将未实际执行的测试标记为 PASS。
18. 未经要求不要提交 Git 或推送远端。

---

## 十六、最终交付要求

完成后提供一份报告：

```text
docs/MANUAL_AGENT_MILESTONE_REPORT.md
```

必须包括：

1. 原项目已有功能。
2. 本次新增功能。
3. 修改的文件。
4. 新增数据库迁移。
5. 新增 HTTP API。
6. 新增 MCP Tools。
7. Agent 身份认证设计。
8. 角色权限设计。
9. 管理界面页面说明。
10. 测试命令及实际执行结果。
11. 端到端测试过程。
12. 未完成的项目。
13. 真实客户端尚未验证的事项。
14. 启动命令和访问地址。
15. Hermes、Codex、Claude Code 的连接方法。

最终运行效果应该是：

```text
Project Center
    |
    +---- Web Admin
    |       |
    |       +---- Projects
    |       +---- Tasks
    |       +---- Agents
    |       +---- Roles
    |       +---- Messages
    |       +---- Events
    |
    +---- MCP Server
            |
            +---- Hermes-PM
            |
            +---- Codex-DEV
            |
            +---- Claude-REVIEW
            |
            +---- Hermes-QA
```

所有 Agent 都由用户手动启动。

所有 Agent 都连接同一个 Project Center。

所有协作信息都保存在中心数据库。

通过 Web UI 可以看到整个团队的任务进展、Agent 状态、角色配置和协作记录。

**最终验收标准：我可以先手动启动四个 Agent，让它们接入同一个 myAIteam，然后通过 Web 管理界面创建任务、分配工作、查看状态，并让它们通过 MCP 完成领取任务、执行汇报、消息通信和结果提交的完整协作流程。**
