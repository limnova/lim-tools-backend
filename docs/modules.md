# 模块开发指南

## 目录职责

```text
backend/
├── cmd/
│   ├── api/                     HTTP 进程入口与退出信号
│   └── migrate/                 数据库迁移命令
├── internal/
│   ├── app/                     依赖组装、路由版本、服务生命周期
│   ├── config/                  配置读取和校验
│   ├── modules/
│   │   └── projects/
│   │       ├── project.go       领域类型、常量、错误、Repository 接口
│   │       ├── validation.go    名称、备注、角色与令牌规范化校验
│   │       ├── service.go       项目业务规则和游标分页逻辑
│   │       ├── shares.go        项目授权与单次邀请规则
│   │       ├── httpapi/         路由、请求解析、HTTP 错误映射
│   │       └── postgres/        按角色优化的 SQL、约束冲突和版本检查
│   └── platform/
│       ├── database/            PostgreSQL 连接池
│       ├── httpx/               输入校验、响应、访问日志、超时、异常恢复和跨站写入检查
│       ├── identity/            Clerk 会话验证和当前访问者
│       └── logging/             JSON 日志、上下文传递和错误分类
├── migrations/                  共享迁移序列和嵌入的 SQL
├── scripts/                     本地开发及测试库管理
└── tests/api/                   HTTP 行为和 PostgreSQL 集成测试
```

## 追踪一次修改

1. [应用入口](../cmd/api/main.go) 加载配置。[服务组装](../internal/app/server.go) 初始化验签器、创建连接池并检查迁移。[路由组装](../internal/app/router.go) 将业务模块注册在受保护的 `/api/v1` 下，[中间件](../internal/app/session.go) 将当前访问者写入请求上下文。
2. [项目接口](../internal/modules/projects/httpapi/handler.go) 用 Gin 注册 `PUT /api/v1/projects/:id`，通过 `ShouldBindUri` 解析路径参数，用 [httpx.BindJSON](../internal/platform/httpx/input.go) 限制正文大小并校验 JSON。将 `c.Request.Context()` 传入业务层。
3. [业务服务](../internal/modules/projects/service.go) 规范化项目名称，通过本模块的 [Repository 接口](../internal/modules/projects/project.go) 写入。
4. [PostgreSQL 实现](../internal/modules/projects/postgres/repository.go) 在同一条更新语句中确认访问者为所有者或已授权编辑者，同时比较并递增版本号。名称唯一性由数据库约束保证，失败时映射为领域错误。
5. 接口层将领域错误转为 HTTP 状态和错误详情。请求 ID 可用于关联前端报错与后端日志。

## HTTP 响应与日志

[项目接口的 `writeResult`](../internal/modules/projects/httpapi/handler.go) 集中处理本模块的结果。新增接口可沿用以下约定。

- 成功时调用 `httpx.Respond(c, status, body)`，直接输出业务 JSON。删除成功传入 `http.StatusNoContent, nil`。编码失败由公共层处理。
- 参数错误用 `httpx.Invalid(c, location, message)`。通过 `errors.Is` 匹配已知业务错误，调用 `httpx.Error(c, status, detail)` 或 `httpx.Problem{...}.Abort(c)`。只把允许客户端看到的信息放入 `Detail`。响应后立即返回。
- 其他错误交给 `httpx.Failure(c, err)`。请求超时返回 504，未知错误返回 500。需要指定其他状态时，可参考 [就绪检查](../internal/app/router.go) 的 503。将底层错误放入 `Problem.Cause`，公共层只在访问日志中记录错误类别。

[HTTP 中间件](../internal/platform/httpx/middleware.go) 负责生成请求 ID 和记录访问结果。向下传递 `c.Request.Context()`，需要额外的业务事件时通过 [`logging.FromContext(ctx)`](../internal/platform/logging/logging.go) 获取带有 `request_id` 和 `method` 的日志实例。例如，调试分页时可记录返回条数。

```go
logging.FromContext(ctx).DebugContext(ctx, "projects listed", "count", len(page.Items))
```

业务事件仅添加经过确认的字段，避免重复记录已交给 HTTP 层的错误。请求正文、凭据、原始 URL 和数据库错误原文可能包含敏感信息。调试方法见 [用请求 ID 排查错误](../README.md#用请求-id-排查错误)。

## 增加一个业务模块

以未来的订单为例。

1. 在 `internal/modules/orders/` 定义订单、状态变化规则、业务错误和该模块需要的存储接口。纯业务测试放在同包的 `*_test.go` 中。
2. 在 `migrations/` 新增下一个编号的 SQL，例如 `00003_create_orders.sql`。在 `orders/postgres/` 实现存储。把必须一起成功的写入放入同一个事务。
3. 在 `orders/httpapi/` 编写请求、响应和错误转换，提供接收 `*gin.RouterGroup` 和业务服务的 `Register` 函数。将 Gin 上下文留在接口层，沿用 [Problem 错误响应](../internal/platform/httpx/problem.go)。
4. 在 `internal/app/` 注入依赖，注册到 `/api/v1` 路由组，并同步更新 [OpenAPI 定义](../internal/app/openapi.yaml)。[路由测试](../internal/app/docs_test.go) 双向核对方法与路径，参数和响应通过接口测试验证。模块间通过使用方定义的小接口协作，避免直接导入对方的 PostgreSQL 实现。
5. 在 `tests/api/` 覆盖成功、校验失败、冲突和数据库约束。用独立测试库验证从空库迁移以及升级后的行为。

如果将来需要独立的任务进程，可以新增 `cmd/worker/`，复用业务服务。只有确实被多个模块使用的技术能力才适合抽到 `internal/platform/`。
