# Project Center

本地部署的多 AI Agent 协作管理中心（Project Center），用于模拟软件开发团队的工作流程。

系统通过统一的中心服务，将不同 AI Agent、开发工具和测试工具组织起来，实现跨机器、跨模型、跨工具的协同开发。

## 技术栈

- 语言：Go（服务端不使用 Python）
- HTTP：Go `net/http`，路由：Chi
- MCP：Go 官方 MCP SDK（第一阶段尚未接入，后续阶段实现）
- 数据库：SQLite（`modernc.org/sqlite`，纯 Go 驱动）
- 数据访问：`database/sql`
- 迁移：轻量自定义迁移（`internal/database/migrations`）
- 日志：`log/slog`
- 配置：TOML（BurntSushi/toml）
- 认证：API Token（第一阶段为框架预留）

## 目录结构

```text
project-center/
├── cmd/server/            # 服务入口
├── internal/
│   ├── api/               # HTTP 接口层（router / middleware / handlers / dto）
│   ├── database/          # SQLite 初始化、迁移、健康检查
│   ├── config/            # TOML 配置读取与校验
│   ├── event/             # 事件处理（后续阶段）
│   ├── executor/          # 外部 Agent 执行适配（后续阶段）
│   ├── git/               # Git 仓库关联（后续阶段）
│   ├── id/                # 稳定唯一 ID 生成
│   ├── logging/           # slog 日志封装
│   ├── mcp/               # MCP 协议层（后续阶段）
│   ├── model/             # 业务数据结构（后续阶段）
│   ├── repository/        # 数据访问层（后续阶段）
│   └── service/           # 业务逻辑层（后续阶段）
├── configs/config.example.toml
├── data/                  # SQLite 数据目录
├── docs/                  # 架构、数据库、API、MCP、开发文档
├── tests/                 # 集成测试与验收测试
├── Makefile
├── go.mod / go.sum
├── TASK.md
├── DEVELOPMENT_STATUS.md
└── README.md
```

## 快速开始

```bash
# 构建
make build

# 运行（默认读取 configs/config.example.toml）
make run
# 或：
go run ./cmd/server --config configs/config.example.toml
```

默认监听 `0.0.0.0:8090`，数据库文件位于 `./data/project.db`。首次启动会自动创建
数据库目录、写入初始表结构（0001_init.sql）并记录迁移结果。

## 第一阶段接口

第一阶段仅实现基础框架与系统状态接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 健康检查 |
| GET | `/healthz` | 健康检查（别名） |
| GET | `/api/v1/system/info` | 服务信息 |
| GET | `/api/v1/system/status` | 服务运行状态 |

错误统一返回格式：

```json
{
  "success": false,
  "error": {
    "code": "TASK_ALREADY_CLAIMED",
    "message": "任务已经被其他 Agent 领取"
  }
}
```

## 当前进度

Phase 1–7 的核心功能均已实现并通过测试（基础框架、核心业务模块、HTTP API、
MCP Server、Agent Executor、测试与质量管理、完整协作流程验收）。
详细进度与测试报告见 [DEVELOPMENT_STATUS.md](DEVELOPMENT_STATUS.md) 和
[docs/TEST_REPORT.md](docs/TEST_REPORT.md)。

## 开发约束

- 遵循 [TASK.md](TASK.md) 的分阶段实施要求，每个阶段完成后再编译、运行、测试。
- 服务端全部使用 Go；不使用 Redis / RabbitMQ / Kafka；使用 SQLite 保存结构化业务数据。
- HTTP API 与 MCP 必须共用同一套 Service Layer（后续阶段实现）。
- 不要把数据库运行数据、Token、敏感配置提交到 Git。
