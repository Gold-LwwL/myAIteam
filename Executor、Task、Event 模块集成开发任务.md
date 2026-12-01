# TASK.md：Executor、Task、Event 三大模块集成

## 1. 项目背景

当前项目已经具备以下基础模块：

- **Task**：任务创建、领取、状态流转、任务管理。
- **Executor**：负责启动外部 Agent CLI，包括 Claude Code、Codex、Hermes 等，并管理执行过程。
- **Event**：记录系统事件，为任务状态变化、Agent 执行过程提供事件追踪能力。

目前三个模块虽然各自具备一定功能，但还没有形成完整的自动化执行链路。

现阶段存在的问题：

1. Task 状态变化不会自动触发 Executor。
2. Executor 可以通过 Execution API 手动启动，但没有真正接入任务生命周期。
3. Executor 执行结果没有完整反馈给 Task。
4. Event 主要用于记录部分操作，没有形成统一的事件驱动机制。
5. Agent 执行开始、完成、失败等关键节点缺少完整事件记录。
6. 系统尚未形成任务分配、Agent 执行、执行结果反馈、任务状态更新的自动闭环。

本次开发的核心目标：

**将 Executor、Task、Event 三个模块真正连接起来，使任务可以自动触发 Agent 执行，Agent 执行结果可以自动反馈给任务系统，并通过 Event 完整记录整个过程。**

---

## 2. 开发原则

### 2.1 保留现有项目结构

必须基于当前项目进行增量开发。

禁止：

- 推倒现有架构重新开发。
- 重写已有 Task、Executor、Event 模块。
- 将现有 Go 项目改造成其他语言。
- 引入微服务架构。
- 引入 Redis、RabbitMQ、Kafka 等额外基础设施。
- 为了实现调度而引入不必要的第三方框架。
- 用大量新的抽象层替代现有 Service 和 Repository。

优先复用现有：

- Service
- Repository
- Model
- Executor Manager
- Agent Adapter
- SQLite 数据库
- HTTP API
- MCP 接口

如果现有代码结构不合理，可以进行必要的小范围调整，但必须说明原因。

### 2.2 模块职责必须明确

三个模块的职责如下。

| 模块 | 主要职责 | 不应该承担的职责 |
|---|---|---|
| Task | 任务生命周期、任务状态、任务分配、任务执行结果 | 直接启动 CLI 进程 |
| Executor | Agent CLI 启动、进程管理、输出收集、超时、取消、执行结果 | 自行决定业务任务状态 |
| Event | 事件产生、持久化、事件查询、事件通知 | 直接修改 Task 状态或启动 CLI |

模块之间通过 Service 层协作。

不要让 Repository 直接调用其他模块的 Repository。

### 2.3 状态必须以数据库为准

Event 是状态变化的记录和通知机制，不是任务状态的唯一数据来源。

Task 的当前状态必须以数据库中的 Task 记录为准。

Executor 的执行状态必须以 Execution 记录为准。

Event 用于记录两者之间发生了什么。

不能只发送内存事件，却不持久化关键状态。

---

## 3. 目标架构

建立以下执行链路：

```text
                 HTTP API / MCP
                       |
                       v
                 Task Service
                       |
                创建或分配任务
                       |
                       v
                 Task Repository
                       |
                       v
                 Event Service
                       |
                  发布事件
                       |
                       v
                Task Dispatcher
                       |
                 获取待执行任务
                       |
                       v
                 Executor Manager
                       |
                 Agent Adapter
                       |
          +------------+------------+
          |            |            |
          v            v            v
       Claude         Codex       Hermes
          |            |            |
          +------------+------------+
                       |
                   执行结果
                       |
                       v
                Execution Manager
                       |
                       v
                  Task Service
                       |
                 更新任务状态
                       |
                       v
                  Event Service
                       |
                 记录执行事件
                       |
                       v
                 SQLite Database
```

注意：

以上是逻辑结构，不要求额外建立独立进程或微服务。

优先在当前 Go 服务内部实现异步 Dispatcher。

---

## 4. Task 模块改造

### 4.1 任务状态与执行状态必须区分

Task 状态表示业务任务生命周期。

Execution 状态表示一次 Agent 执行过程。

两者不能混为一谈。

建议检查现有状态定义，并在尽量兼容现有代码的基础上实现以下语义。

Task 状态：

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
   +------> rejected
   |           |
   |           v
   |       assigned
   |
   v
testing
   |
   +------> failed
   |
   v
completed
```

如果当前项目使用了不同的状态名称，不要强行替换名称，应当映射到现有状态。

Execution 状态：

```text
pending
   |
   v
starting
   |
   v
running
   |
   +------> succeeded
   |
   +------> failed
   |
   +------> cancelled
   |
   +------> timeout
```

一个 Task 可以关联多次 Execution。

例如：

```text
Task #100
  |
  +-- Execution #1：Claude 开发，失败
  |
  +-- Execution #2：Claude 重试，成功
  |
  +-- Execution #3：Codex 审查，发现问题
  |
  +-- Execution #4：Claude 修复，成功
```

必须保留历史执行记录，不能用新 Execution 覆盖旧记录。

### 4.2 Task 必须关联 Agent

任务被分配后，必须明确知道由哪个 Agent 执行。

至少需要关联：

- task_id
- assigned_agent_id
- assigned_role
- assigned_at

如果现有 Task Model 已有对应字段，直接复用。

如果没有，则进行必要的数据库迁移。

### 4.3 Task 提交执行

Task Service 应提供统一的执行入口。

逻辑上至少需要：

```go
SubmitTaskForExecution(ctx, taskID)
```

该方法负责：

1. 查询任务。
2. 检查任务状态。
3. 检查任务是否已经分配 Agent。
4. 检查是否存在正在运行的 Execution。
5. 更新任务状态。
6. 持久化状态变化。
7. 产生 TASK_EXECUTION_REQUESTED 事件。
8. 通知 Dispatcher。

注意：

Task Service 不直接启动 CLI。

### 4.4 执行结果回调

Executor 完成任务后，必须将执行结果反馈给 Task Service。

逻辑接口：

```go
HandleExecutionResult(ctx, executionID, result)
```

根据 Execution 结果更新对应任务。

处理规则：

| Execution 结果 | Task 处理 |
|---|---|
| succeeded | 根据任务类型进入 submitted 或其他合理的后续状态 |
| failed | 记录失败信息，保留任务并标记可恢复状态 |
| timeout | 记录超时原因，允许后续重新执行 |
| cancelled | 记录取消原因，不得错误地标记为 completed |

特别注意：

Executor 执行成功，不代表整个 Task 已经完成。

例如：

DEV Agent 开发成功，只代表代码已经提交，不能直接把任务标记为 completed。

应该进入 submitted，等待 REVIEW。

REVIEW Agent 执行成功，也不一定意味着审核通过，必须根据审核结果决定下一步。

---

## 5. Executor 模块改造

### 5.1 Executor 必须真正接入 Task

当前 Executor 可以手动通过 Execution API 启动。

本次必须增加 Task 驱动的自动执行能力。

执行时必须能够获取：

- Task ID
- Project ID
- Agent ID
- Agent Role
- Task Title
- Task Description
- Task Requirements
- Task Dependencies
- Previous Execution History
- Related Review Records
- Related Bug Records
- Git Repository Information
- Relevant Artifacts

不要让 Claude、Codex 或 Hermes 只拿到一个简单的任务标题就开始工作。

必须尽量复用当前项目已有的任务数据。

如果当前项目缺少统一的任务上下文查询方法，增加：

```http
GET /api/v1/tasks/{task_id}/context
```

返回结构至少包含：

```json
{
  "task": {},
  "project": {},
  "assigned_agent": {},
  "dependencies": [],
  "messages": [],
  "reviews": [],
  "bugs": [],
  "git": {},
  "artifacts": [],
  "execution_history": [],
  "acceptance_criteria": []
}
```

字段应根据现有 Model 调整，不要为了凑齐结构制造没有实际数据的字段。

### 5.2 Executor 启动流程

Dispatcher 收到任务执行请求后：

1. 查询 Task。
2. 检查 Task 是否允许执行。
3. 获取分配的 Agent。
4. 获取任务上下文。
5. 根据 Agent 配置选择对应 Adapter。
6. 创建 Execution 记录。
7. 记录 EXECUTION_STARTED 事件。
8. 启动 Agent CLI。
9. 持续收集 stdout、stderr 和执行状态。
10. 将执行结果持久化。
11. 调用 Task Service 反馈结果。
12. 产生 EXECUTION_COMPLETED 或 EXECUTION_FAILED 事件。

执行过程必须异步进行。

HTTP 请求不能一直等待 Agent CLI 执行完成。

### 5.3 Adapter 统一接口

检查当前 Claude、Codex、Hermes Adapter。

尽量保持现有接口兼容。

所有 Adapter 必须支持统一的执行生命周期：

- Start
- Output
- Wait
- Cancel
- Result

如果当前实现已经具备这些能力，不要重复开发。

### 5.4 Execution 与 Task 必须建立关联

每次 Execution 必须至少记录：

```text
execution_id
task_id
project_id
agent_id
agent_role
adapter
status
started_at
finished_at
exit_code
error
stdout
stderr
```

具体字段可以根据当前数据库结构调整。

要求：

1. Execution 必须能够反查所属 Task。
2. Task 必须能够查询历史 Execution。
3. 一个 Task 允许多次 Execution。
4. 每次重试都创建新的 Execution。
5. 不能重复启动同一个 Task 的并发执行。
6. 进程退出后必须持久化最终状态。

### 5.5 执行超时与取消

必须处理：

- Agent CLI 启动失败。
- CLI 异常退出。
- 执行超时。
- 用户取消任务。
- 服务关闭。
- 服务重启。

不能出现：

Execution 已经失败，但 Task 仍然永久处于 running。

不能出现：

Task 已经取消，但后台 CLI 仍然无限运行。

服务退出时应尽可能优雅地停止或记录正在运行的执行。

---

## 6. Event 模块改造

Event 必须成为 Task 与 Executor 之间的统一事件记录机制。

### 6.1 统一事件结构

检查当前 Event Model。

如果现有字段不足，进行兼容性扩展。

建议事件至少包含：

```text
event_id
event_type
project_id
task_id
execution_id
agent_id
actor_type
actor_id
payload
created_at
```

其中：

- event_type：事件类型。
- project_id：所属项目。
- task_id：关联任务。
- execution_id：关联执行记录。
- agent_id：触发事件的 Agent。
- actor_type：system、agent、user。
- actor_id：具体触发者。
- payload：事件详细数据。

允许部分关联字段为空，但必须明确各事件的字段要求。

### 6.2 必须记录的事件

Task 相关：

```text
TASK_CREATED
TASK_ASSIGNED
TASK_EXECUTION_REQUESTED
TASK_STARTED
TASK_SUBMITTED
TASK_REVIEWED
TASK_REJECTED
TASK_COMPLETED
TASK_FAILED
TASK_CANCELLED
```

Execution 相关：

```text
EXECUTION_CREATED
EXECUTION_STARTED
EXECUTION_OUTPUT
EXECUTION_COMPLETED
EXECUTION_FAILED
EXECUTION_TIMEOUT
EXECUTION_CANCELLED
```

Agent 相关：

```text
AGENT_ASSIGNED
AGENT_EXECUTION_REQUESTED
AGENT_EXECUTION_FINISHED
```

Review 相关：

```text
REVIEW_CREATED
REVIEW_APPROVED
REVIEW_REJECTED
```

如果现有事件已经覆盖某些场景，直接复用。

不要因为事件名称不同而重复建立相同语义的事件。

### 6.3 事件必须与业务操作保持一致

重点解决数据库状态和事件记录不一致的问题。

例如：

更新 Task 状态成功，但 Event 写入失败，不能导致系统认为任务已经完整完成了事件发布。

优先采用 SQLite 事务：

```text
BEGIN TRANSACTION

1. 更新 Task
2. 写入 Event

COMMIT
```

如果事件需要通知 Dispatcher，则采用：

```text
业务事务：
    更新 Task
    写入待处理事件

事务提交后：
    通知 Dispatcher
```

不能在数据库事务提交之前启动外部 CLI。

### 6.4 事件通知机制

本次不引入 Redis、MQ 或 Kafka。

优先采用：

- SQLite 持久化事件。
- Go channel 作为进程内唤醒机制。
- 后台 Dispatcher 作为事件消费者。
- 数据库扫描作为恢复和兜底机制。

注意：

Go channel 不能作为唯一事件存储。

即使进程崩溃，尚未处理的任务执行请求也必须能够在服务重启后恢复。

建议实现：

```text
Event Repository
      |
      v
Event Service
      |
      +------> SQLite 持久化
      |
      +------> Dispatcher 通知
                       |
                       v
                 Task Dispatcher
```

如果项目已经有其他事件订阅机制，优先复用。

### 6.5 事件消费状态

需要避免事件被重复消费导致同一任务重复启动。

可以增加事件消费状态，或者采用其他可靠的去重方案。

至少要保证：

- 同一执行请求不能重复创建有效的并发 Execution。
- 已处理的事件不能再次启动相同任务。
- Dispatcher 崩溃后可以继续处理未完成事件。
- 重复通知不会造成重复执行。

事件消费状态如果采用数据库持久化，应明确其状态流转。

例如：

```text
pending
   |
   v
processing
   |
   +------> completed
   |
   +------> failed
```

需要考虑服务异常退出后 processing 状态的恢复。

---

## 7. Dispatcher：连接三个模块的核心

这是本次开发的重点。

需要增加或完善一个 Dispatcher，负责将 Task 事件转换为 Executor 执行请求。

不要求新建独立服务。

可以放在当前项目已有的 Service 或 Executor 相关目录中，但必须保持职责清晰。

### 7.1 Dispatcher 职责

Dispatcher 负责：

1. 监听任务执行请求。
2. 查询待执行任务。
3. 校验任务状态。
4. 校验 Agent 分配情况。
5. 获取任务上下文。
6. 创建 Execution。
7. 启动 Executor。
8. 监听执行结果。
9. 调用 Task Service 更新状态。
10. 记录相关 Event。
11. 处理失败和异常恢复。

### 7.2 Dispatcher 不负责

Dispatcher 不应该：

- 自己修改数据库表。
- 自己拼接 SQL。
- 绕过 Task Service 修改任务状态。
- 绕过 Executor Manager 启动 CLI。
- 自己实现 Claude、Codex、Hermes 的 Adapter。
- 将执行结果直接写入 Task Repository。

所有业务状态修改必须通过对应 Service 完成。

### 7.3 并发控制

必须保证：

同一个 Task 同一时刻最多只有一个有效的执行实例。

多个 Dispatcher Worker 同时收到相同任务时，也不能重复启动。

不能只依赖 Go mutex。

因为数据库是最终状态来源，必须使用数据库事务和必要的条件更新实现并发保护。

需要验证：

- 两个 Worker 同时领取同一 Task。
- 同一个事件重复通知。
- 服务重启后重新扫描待执行事件。
- 上一次 Execution 尚未结束时收到新的执行请求。

---

## 8. 失败恢复机制

必须考虑服务异常和 Agent 执行失败。

### 8.1 进程异常退出

如果 Go 服务异常退出：

- 已经持久化的 Task 状态不能丢失。
- 已经创建的 Execution 不能丢失。
- 未处理的执行请求不能丢失。
- 重新启动后能够识别异常中断的 Execution。

不能简单地把所有 running 状态都标记为成功。

需要识别：

- 是否仍然存在对应的外部进程。
- 是否可以恢复监控。
- 是否已经无法恢复。

如果不能恢复，应记录明确的中断原因，并将 Task 恢复到可重新执行的状态。

### 8.2 自动重试

本次可以实现基础重试机制，但必须谨慎。

要求：

- 失败原因可查询。
- 重试次数可记录。
- 每次重试创建新的 Execution。
- 支持最大重试次数配置。
- 不允许无限重试。
- 超时与普通执行失败需要区分。

特别注意：

Agent 执行失败不代表没有产生副作用。

例如 Agent 可能已经修改文件或提交 Git，只是在最后一步退出失败。

因此重试前必须检查当前工作目录和 Git 状态。

不能无条件重复执行已经完成的操作。

### 8.3 用户取消

用户取消 Task 时：

1. 更新 Task 状态。
2. 记录 TASK_CANCELLED。
3. 查找关联的运行中 Execution。
4. 调用 Executor Cancel。
5. 记录 EXECUTION_CANCELLED。
6. 持久化最终结果。

如果 CLI 无法立即终止，应记录取消请求和实际终止状态，不能提前伪造 Execution 已经结束。

---

## 9. 与现有 HTTP API 和 MCP 集成

不能只在内部实现 Dispatcher，而让外部接口无法使用。

需要检查现有 HTTP API 和 MCP 工具。

保证：

1. HTTP 创建任务后，可以正常分配 Agent。
2. HTTP 提交执行请求后，可以触发 Dispatcher。
3. MCP 创建任务后，可以触发同一套 Task Service。
4. MCP 提交执行请求后，可以触发同一套 Dispatcher。
5. HTTP 和 MCP 查询到的 Task、Execution、Event 数据一致。
6. 用户可以查询任务的执行历史。
7. 用户可以查询具体 Execution 的输出和错误信息。
8. 用户可以取消正在运行的 Execution。

HTTP 和 MCP 不能各自实现一套独立执行逻辑。

必须共用同一套 Service。

---

## 10. 必须修复的相关缺陷

根据此前验收报告，本次集成还必须处理以下与执行闭环直接相关的问题。

### D1：DEV 自审绕过

修复 reviewer_agent_id 为空时允许自审的问题。

必须保证：

- DEV 不能审核自己提交的任务。
- 审核人必须明确。
- 审核身份必须经过服务端验证。
- 不能通过缺少 reviewer_agent_id 绕过检查。

### D2：任务进度未持久化

任务进度不能只写入 Event payload。

必须持久化到 Task 对应的数据记录中。

并保证：

- 更新进度时写入数据库。
- Event 同步记录进度变化。
- 查询 Task 可以直接得到当前进度。
- 服务重启后进度不丢失。

### D3：Review 状态校验

审核操作必须检查 Task 当前状态。

不允许任意状态的任务直接进入 testing。

必须验证合法状态流转。

### D8：Event 缺少 Agent 信息

修复事件缺少 agent 身份的问题。

至少保证：

- Agent 发起的操作可以追踪到 Agent。
- Executor 启动和结束事件可以追踪到对应 Agent。
- Review 事件可以追踪到审核 Agent。
- System 自动操作可以区分于 Agent 主动操作。

D5（Bug close API）和 D6（项目级 Token 权限隔离）如果与本次执行链路发生直接交互，也必须保证不会破坏现有权限和 Bug 生命周期；不要借本次任务扩大范围进行无关重构。

---

## 11. 测试要求

本次不能只通过单元测试就宣称完成。

必须增加真实的模块集成测试。

### 11.1 Mock Agent CLI

不要求测试时调用真实 Claude、Codex 或 Hermes API。

应该编写一个测试用 Mock Agent CLI 程序。

Mock CLI 至少支持：

- 正常执行并退出 0。
- 输出 stdout。
- 输出 stderr。
- 非零退出码。
- 延迟执行。
- 超时。
- 被取消。
- 执行过程中异常退出。

Mock CLI 必须通过现有 Executor Adapter 或实际执行入口启动。

不能直接在测试中手动修改 Task 状态来模拟执行完成。

### 11.2 必须实现的集成测试

#### 测试一：正常执行

```text
1. 创建 Project
2. 创建 Agent
3. 创建 Task
4. 分配 Agent
5. 提交 Task 执行请求
6. Event 被持久化
7. Dispatcher 收到请求
8. Executor 创建 Execution
9. Mock CLI 启动
10. Mock CLI 输出内容
11. Mock CLI 正常退出
12. Execution 状态更新为 succeeded
13. Task 状态更新为 submitted
14. Event 记录执行完成
```

验证：

- Task 状态正确。
- Execution 状态正确。
- Event 完整。
- stdout/stderr 正确保存。
- Task 和 Execution 关联正确。

#### 测试二：执行失败

Mock CLI 返回非零退出码。

验证：

- Execution 标记为 failed。
- 失败原因持久化。
- Task 不会被错误标记为 completed。
- Event 正确记录失败。
- 允许后续重新执行。

#### 测试三：执行超时

Mock CLI 长时间运行。

验证：

- 超时可以被检测。
- CLI 被正确终止。
- Execution 标记为 timeout。
- Task 状态正确。
- Event 正确记录。

#### 测试四：执行取消

执行过程中取消 Task。

验证：

- Executor 收到取消请求。
- CLI 被终止。
- Execution 状态正确。
- Task 状态正确。
- Event 正确记录。

#### 测试五：重复事件

向 Dispatcher 重复发送同一个任务执行事件。

验证：

- 不会创建多个有效的并发 Execution。
- 不会重复启动 CLI。
- 不会造成 Task 状态错乱。

#### 测试六：并发执行

两个 Worker 同时处理同一个 Task。

验证：

- 只有一个 Worker 能成功启动执行。
- 数据库状态保持一致。
- 不存在重复 Execution。

#### 测试七：服务重启恢复

模拟以下场景：

1. 创建 Task。
2. 提交执行请求。
3. Event 已持久化。
4. Dispatcher 尚未处理。
5. 模拟服务重启。
6. 重新启动 Dispatcher。

验证：

- Dispatcher 能找到未处理事件。
- 能够继续执行。
- 不会丢失任务。

还需要测试：

Execution 已经进入 running，服务异常退出后的恢复处理。

#### 测试八：Task 上下文传递

验证 Agent 执行时能够获得完整任务上下文。

至少验证：

- Task ID
- Project ID
- Agent ID
- Task Description
- Requirements
- Dependencies
- Execution History

不能只验证 Adapter 收到了一个 Task ID。

### 11.3 测试命令

必须通过：

```bash
go build ./...
go test ./...
go test -race ./...
go vet ./...
```

所有测试必须使用独立的临时 SQLite 数据库。

不能依赖开发环境中的正式数据库。

---

## 12. 日志与可观测性

必须能够从日志和数据库中追踪完整执行过程。

建议统一记录：

```text
task_id
execution_id
event_id
agent_id
adapter
```

日志示例：

```text
[INFO] task execution requested task_id=100
[INFO] dispatcher accepted task_id=100
[INFO] execution created execution_id=500 task_id=100
[INFO] agent started agent_id=10 adapter=claude
[INFO] execution completed execution_id=500 exit_code=0
[INFO] task submitted task_id=100
[INFO] event persisted event_type=EXECUTION_COMPLETED
```

出现异常时，必须能够通过 task_id 找到：

- Task 当前状态。
- 所有 Execution。
- 所有 Event。
- Agent 执行输出。
- 失败原因。
- 重试历史。

---

## 13. 最终验收标准

本次开发完成后，必须满足以下条件。

| 编号 | 验收项目 | 要求 |
|---|---|---|
| A01 | Task 与 Executor 集成 | Task 可以自动触发 CLI |
| A02 | Executor 与 Task 集成 | 执行结果可以反馈 Task |
| A03 | Task 与 Event 集成 | Task 状态变化产生持久化事件 |
| A04 | Executor 与 Event 集成 | 执行开始、完成、失败均产生事件 |
| A05 | Agent 关联 | 执行记录和事件可以追踪 Agent |
| A06 | 任务上下文 | Agent 获得完整任务上下文 |
| A07 | 异步执行 | HTTP/MCP 不等待 CLI 完成 |
| A08 | 并发控制 | 同一 Task 不重复并发执行 |
| A09 | 失败处理 | 失败、超时、取消均有明确状态 |
| A10 | 重启恢复 | 未处理任务可以恢复 |
| A11 | 历史记录 | 多次 Execution 完整保留 |
| A12 | HTTP/MCP | 共用同一套业务逻辑 |
| A13 | D1 修复 | 不允许 DEV 自审 |
| A14 | D2 修复 | Task 进度持久化 |
| A15 | D3 修复 | Review 状态校验 |
| A16 | D8 修复 | Event 记录 Agent 身份 |
| A17 | 自动化测试 | 集成测试通过 |
| A18 | Race 检查 | go test -race 通过 |

其中 A01、A02、A03、A04、A08、A10 是本次最重要的验收项目。

如果这几个项目没有完成，不允许将本次开发标记为 PASS。

---

## 14. 开发顺序

请按照以下顺序实施。

### Phase 1：代码审查

先检查当前项目：

- Task Model
- Task Repository
- Task Service
- Event Model
- Event Repository
- Event Service
- Executor Manager
- Agent Adapter
- Execution Model
- Execution Repository
- HTTP API
- MCP Tools
- 数据库迁移机制

输出当前真实架构和需要修改的文件清单。

不要只根据文件名推测功能，必须阅读实际实现。

### Phase 2：模块集成

完成：

1. Task 执行请求机制。
2. Event 持久化与通知。
3. Dispatcher。
4. Executor 自动启动。
5. Execution 与 Task 关联。
6. 执行结果回调。
7. Task 状态更新。
8. Event 完整记录。

### Phase 3：可靠性

完成：

1. 并发控制。
2. 重复事件处理。
3. 超时。
4. 取消。
5. 失败恢复。
6. 服务重启恢复。

### Phase 4：缺陷修复

完成 D1、D2、D3、D8。

### Phase 5：测试与验收

完成全部集成测试。

运行：

```bash
go build ./...
go test ./...
go test -race ./...
go vet ./...
```

最终输出：

```text
ACCEPTANCE_REPORT.md
```

报告必须逐项列出：

- 已完成内容。
- 修改的文件。
- 数据库迁移。
- 新增接口。
- 新增事件。
- 测试用例。
- 测试结果。
- 尚未完成的项目。
- 已知问题。
- 是否满足最终验收标准。

不能把未测试的功能标记为 PASS。

---

## 15. 最终目标：真正的自动执行闭环

本次开发最终必须实现下面的流程：

```text
Hermes / HTTP / MCP
        |
        v
    创建 Task
        |
        v
    分配 Claude
        |
        v
    Task 提交执行请求
        |
        v
    Event 持久化
        |
        v
    Dispatcher 自动调度
        |
        v
    Executor 启动 Claude
        |
        v
    Claude 完成开发
        |
        v
    Execution 保存结果
        |
        v
    Task 进入 submitted
        |
        v
    Event 记录提交
        |
        v
    分配 Codex 审查
        |
        v
    Codex 自动执行审查
        |
        +------> 审查通过
        |             |
        |             v
        |          QA / 验收
        |             |
        |             v
        |          Task completed
        |
        +------> 审查失败
                      |
                      v
                 创建修复任务
                      |
                      v
                 Claude 自动修复
                      |
                      v
                 再次提交审查
```

注意：

本次首先实现 Task、Executor、Event 三个模块的可靠连接。

不要为了实现完整的 Agent 团队协作而擅自扩大范围，重新设计 Project、Review、Bug、Git 等模块。

但必须确保本次接口设计能够支持后续增加：

- 自动分配 Agent。
- 多 Agent 协作。
- Review 自动触发。
- Bug 自动修复。
- QA 自动验收。
- Agent 消息与交接。
- 执行失败自动恢复。

**最终验收不是三个模块各自的测试通过，而是必须通过 Mock Agent CLI，证明一个 Task 能够从数据库中的执行请求开始，经过 Event、Dispatcher、Executor，最终将真实执行结果反馈回 Task，并且整个过程可以追踪、恢复和审计。**