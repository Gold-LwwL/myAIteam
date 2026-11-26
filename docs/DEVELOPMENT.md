# 开发说明

## 环境

- Go 1.27.x（实际构建时 `go version`）
- 数据库驱动：`modernc.org/sqlite`
- 路由：`github.com/go-chi/chi/v5`
- 配置：`github.com/BurntSushi/toml`
- 日志：`log/slog`

## 构建与运行

```bash
make build          # 编译到 bin/project-center
make run            # 使用 configs/config.example.toml 运行
go run ./cmd/server --config configs/config.example.toml
go run ./cmd/server --issue-token   # 签发默认权限 Token（测试辅助）
```

## 测试

```bash
go test ./...
go test -race ./...
```

## 开发阶段

| 阶段 | 内容 | 状态 |
|---|---|---|
| Phase 1 | 项目基础框架：配置、日志、SQLite 初始化、迁移、HTTP Server、Health、统一错误 | 已完成 |
| Phase 2 | 核心业务模块：Project/Agent/Task/Message/Bug/Event Service、Repository、任务状态机、任务依赖 | 已完成 |
| Phase 3 | HTTP API 完整实现：业务接口、认证、权限、集成测试、API 文档 | 进行中 |
| Phase 4 | MCP Server：Tools/Resources/Prompts、stdio 与 Streamable HTTP | 未开始 |
| Phase 5 | Agent Adapter：Executor、Claude Code / Codex / Hermes 适配、超时与取消 | 未开始 |
| Phase 6 | 测试与质量：Review/Test Service、Artifact、Bug 与测试关联、验收 | 未开始 |
| Phase 7 | 完整协作流程端到端测试（HTTP + MCP） | 未开始 |

## 约定

- 每个 Phase 完成后，实际编译、运行并通过测试后再进入下一阶段。
- 提交信息示例（见 TASK.md 17.3）：`feat: ...`, `test: ...`。
- 不要把数据库运行数据、Token、敏感配置提交到 Git。
- 每完成一个阶段更新 `DEVELOPMENT_STATUS.md`。

## 已知技术风险

- SQLite 单连接（`SetMaxOpenConns(1)`）串行化写入，保证并发领取不重复；后续如需更高并发读需调整连接池。
- 各外部 CLI 参数需在 Phase 5 基于实际安装版本核对，不凭空假设。
