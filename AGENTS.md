# AGENTS.md

面向 AI 代理的项目约定。跨仓库契约以 `Felix2yu/.github` 为准，HTTP 规范见
[`docs/api-contract.md`](https://github.com/Felix2yu/.github/blob/main/docs/api-contract.md)。

## 项目概览

知常（zhichang）是自托管 Apple Health 数据平台：Health Auto Export 同步入库（TimescaleDB / PostgreSQL 18），
提供 Web 仪表盘与 MCP 查询。Go 1.27 + chi + pgx v5；前端 SvelteKit 3 + Svelte 5 + Tailwind v4 + ECharts 6，
构建产物 `go:embed all:build` 内嵌进 `bin/zhichangd`。

## 目录

- `cmd/zhichangd/`：服务 main（含 `migrate` / `seed-metrics` / `doctor` / `mcp` 子命令与 `backup`）
- `cmd/devdb/`：本地开发数据库工具
- `internal/api/`：REST 与仪表盘（`WriteJSON` / `WriteError` / `WriteInternalError`）
- `internal/ingest/`：HAE 解析、入库流水线与 HTTP 推送入口
- `internal/auth/`：会话 Cookie 与令牌门禁；`internal/mcp/`：MCP 服务端
- `internal/store/postgres/`：pgx 存储与迁移；`migrations/` 是嵌入 SQL
- `web/`：SvelteKit 前端工程；`scripts/build.sh`：构建入口

## 命令

```bash
make build / dev / test / cover / lint / lint-strict / fmt / web / check
make migrate / seed / doctor / mcp / docker / clean
```

前端一律用 pnpm，禁止生成 `package-lock.json` / `yarn.lock` / `bun.lockb`。

## 技术约束

- Go 1.27；数据库 TimescaleDB 2.x（PostgreSQL 18），迁移必须带版本且可重复执行
- 路由用 chi；HTTP handler 只做参数校验与转发，业务在 `pipeline` / `store`
- 会话 Cookie 走 `HttpOnly` + `SameSite=Lax`，写请求校验来源；启用登录后 `/healthz` 仍免鉴权
- 配置优先级 `flag > env > 配置 > 默认`；环境变量前缀 `ZHICHANG_`

## HTTP 契约

- 提供免鉴权 `GET /healthz`（不依赖数据库；同时保留 `/api/health` 别名）
- 错误体冻结为 `{"error":"...","status":500}`；5xx 统一走 `WriteInternalError`，不泄露 `err.Error()` / SQL
- 新接口路径小写 kebab-case、复数、`{id}`、动作子命令 `POST /api/resources/{id}/verb`

## 改动后自查

1. `gofmt -l .` 无输出
2. `go vet ./...`
3. `go test ./...`（集成测试首次会自举 PostgreSQL，约 30MB 下载）
4. `cd web && pnpm run check && pnpm run build`
5. `make lint`

## 不要做

- 不要绕过 `internal/auth` 另写鉴权；不要在未配置令牌时默认放开写接口
- 不要把 `err.Error()`、SQL 或数据库连接信息拼进 5xx 响应
- 不要在 handler 里直接写 SQL，统一走 `internal/store/postgres`
