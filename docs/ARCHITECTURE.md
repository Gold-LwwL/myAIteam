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
