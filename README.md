# Go 后端

采用模块化单体。一个 Gin HTTP 服务承载多个业务模块，另有独立的数据库迁移命令。业务代码按领域放在 [internal/modules](internal/modules/) 下，项目示例包含完整的读写流程。

## 本地启动

需要 Go 1.26.10 或更高版本，以及 PostgreSQL。以下命令均在 `backend/` 下执行。

### 使用独立开发库

安装 PostgreSQL 服务端工具后，在 Linux、macOS 或 WSL 下运行以下命令。

```bash
./scripts/dev-db.sh start
go run ./cmd/migrate up
go run ./cmd/api
```

脚本使用 `pg_config` 或 `pg_ctl` 查找工具。也可以通过 `PG_BINDIR` 指定包含 `initdb`、`pg_ctl` 和 `psql` 的目录。

- 数据位于 `${XDG_DATA_HOME:-$HOME/.local/share}/react-demo/postgres`，通过当前用户私有的 Unix 套接字连接。脚本创建 `react_demo` 开发库和 `react_demo_test` 测试库。
- 首次启动会在缺少 `.env` 时生成本机配置。已有文件会保留。运行迁移前请确认当前连接串指向目标数据库。
- `./scripts/dev-db.sh status` 查看状态，`./scripts/dev-db.sh stop` 停库并保留数据。下次开发运行 `start` 即可复用。

### 使用自行管理的 PostgreSQL

先创建专用数据库和账号，参考 [.env.example](.env.example) 在 `backend/.env` 中填写连接串。再执行 `go run ./cmd/migrate up` 和 `go run ./cmd/api`。迁移账号需要有建表权限。

| 环境变量 | 用途 | 默认值 |
| --- | --- | --- |
| `REACT_DEMO_DATABASE_URL` | PostgreSQL 连接串，包含库名 | 必填 |
| `REACT_DEMO_ADDR` | 服务监听地址 | `127.0.0.1:8080` |
| `REACT_DEMO_LOG_LEVEL` | API 最低日志级别，可用 `debug`、`info`、`warn`、`error` | `info` |
| `GIN_MODE` | Gin 运行模式，由 API 进程环境指定 | `release` |
| `REACT_DEMO_TEST_DATABASE_URL` | 集成测试专用库，仅从进程环境读取 | 留空时跳过数据库集成测试 |

进程环境变量优先于当前工作目录的 `.env`。示例未配置登录和权限校验，适合本机联调。接入真实业务前，应配置访问控制并限制接口文档的访问范围。

## 接口调试

可在 [Swagger UI](http://127.0.0.1:8080/docs) 中直接发起请求。页面资源从 CDN 加载。服务从嵌入的 [OpenAPI 定义](internal/app/openapi.yaml) 提供 [JSON](http://127.0.0.1:8080/openapi.json) 和 [YAML](http://127.0.0.1:8080/openapi.yaml)，并保留 `/openapi-3.0.json` 和 `/openapi-3.0.yaml`。接口变更需同步修改定义并重新构建。

项目写入请求的 JSON 正文上限为 16 KiB。格式错误返回 400，超限返回 413，不支持的媒体类型返回 415，字段或参数校验失败返回 422。成功时直接返回资源或分页对象，删除成功返回空的 204 响应。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/healthz` | 服务进程存活检查 |
| GET | `/readyz` | PostgreSQL 连通性检查，异常时返回 503 |
| POST | `/api/v1/projects` | 创建项目，请求体为 `{"name":"研发计划"}` |
| GET | `/api/v1/projects?limit=20` | 按 ID 升序分页，下一页传 `after=<nextAfter>` |
| GET | `/api/v1/projects/{id}` | 读取项目和当前版本号 |
| PUT | `/api/v1/projects/{id}` | 修改名称，请求体为 `{"name":"研发计划二期","version":1}` |
| DELETE | `/api/v1/projects/{id}?version=2` | 删除对应版本，成功返回 204 |

列表的 `limit` 取值为 1 到 100。没有 `nextAfter` 时已到最后一页。写操作须使用最近读取到的版本号。发生冲突时，根据错误响应里的 `type` 决定下一步。

- `urn:react-demo:project-name-taken` 表示同名项目已存在。
- `urn:react-demo:project-version-conflict` 表示版本已过期。重新查询后再决定是否提交修改。

## 用请求 ID 排查错误

服务为每次请求生成 `X-Request-ID` 响应头。错误正文使用 `application/problem+json`，其中的 `requestId` 与响应头一致。路由不存在时的 404 和方法不支持时的 405 也遵循这个格式，405 还会返回 `Allow` 响应头。可以用下面的请求查看校验错误。

```bash
curl -i 'http://127.0.0.1:8080/api/v1/projects?limit=0'
```

```json
{
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "validation failed",
  "requestId": "TEGBNBFFPCC65OOT5C2UNFPSEI",
  "errors": [{"location": "query", "message": "after 须为非负整数，limit 须为 1 到 100 的整数"}]
}
```

在 API 标准输出中按 `request_id` 查找同一次请求。默认每次请求结束时输出一条 JSON 访问日志，成功为 `INFO`，4xx 为 `WARN`，5xx 和 panic 为 `ERROR`。例如，设置 `REACT_DEMO_LOG_LEVEL=warn` 会过滤正常访问日志。

| 字段 | 排查用途 |
| --- | --- |
| `method`、`route`、`status` | 定位请求方法、路由模板和响应状态。未匹配路由或在路由前被拒绝时，`route` 为空 |
| `duration_ms`、`response_bytes` | 查看耗时与响应正文字节数。HEAD 和 204 的正文为零字节 |
| `problem_type`、`error_type` | 按业务冲突类型或内部错误类别排查。访问日志省略请求头、原始路径、查询串、正文和底层错误原文 |
| `aborted`、`stack` | 响应中断时标记 `aborted`。panic 时记录调用栈。中断前尚未写出响应头时，日志中的 `status` 为 0 |

## 迁移与验证

```bash
go run ./cmd/migrate status
go run ./cmd/migrate up
go vet ./...
go test ./...
./scripts/dev-db.sh test
```

迁移 SQL 内嵌在二进制中。新增迁移后需要重新构建。API 启动时检查迁移，缺少迁移会报错。若需回退最近一次迁移，先核对数据库和 SQL 的 Down 部分，再运行 `go run ./cmd/migrate down`。首个迁移的回退操作会删除项目表和数据。

普通测试无需启动数据库。脚本的 `test` 命令使用专用测试库，并为每次测试创建随机 schema，结束后清理该 schema。使用自行管理的专用测试库时，设置 `REACT_DEMO_TEST_DATABASE_URL` 后运行 `go test -count=1 ./...`。支持 Go 竞态检测的环境可以加 `-race`。

目录边界、请求流程与新增模块步骤见 [模块开发指南](docs/modules.md)。
