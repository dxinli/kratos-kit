# 应用模板契约

## Update 2026-12-18

应用层新增 `admin`：`app new <name> --admin` 输出到 `app/admin/<name>`，元数据记 `layer = "admin"`。模板目录仍只有 `app/{base,service,interface}`、`compose/{service,interface}`、`docker/{service,interface}`；`admin` 直接复用 `service` 模板树与同名 Compose/Docker 模板，只是输出路径和渲染的 `Layer` 值为 `admin`，因此生成的源码除 `app/admin` 路径与层名外与 `service` 一致。模板变量新增 `IsAdmin`。

## Update 2026-12-16

`layout/` 只保留工程骨架与工具配置，不再携带参考应用、`api/` 契约与生成 TS：参考应用 `staff` / `fulfillment` 已删除，`project new` 生成的 `api/`、`app/` 仅保留 README 目录说明，应用骨架与契约全部由 `app new` 模板生成（含 `error_reason.proto`）。layout 的 Makefile / CI 在骨架期跳过没有 proto 或 app 的步骤。layout 的 `go.mod` 只承载 Go 版本 / toolchain 与项目级 `tool` 指令及其版本；应用骨架与生成代码直接需要的运行库基线（Kratos v3、grpc、protobuf、protovalidate、genproto API、wire）随 `app new` 发布，由 `app new` 补写缺失的 `require` 到项目 `go.mod`（已有条目保留版本），生成后执行 `go mod tidy` 再跑 wire。组件声明依赖由 `app component add` 按组件清单追加；传递依赖与 direct / indirect 标注由 `go mod tidy` 维护。

## Update 2026-12-13

`app new` 不再生成空 `message Data`；`Data` 消息与 `Data data = 2` 由首个声明 Data 字段的数据组件在安装时按需创建（ADR-0004）。`grpc-client` 仍保留为组件，但只安装 `Clients` 壳与接缝；`Data` 的强类型下游字段、按 RPC service 命名的适配器与 endpoint 由 `gen data --downstream` 生成，不再使用连接 map（ADR-0005）。下文涉及这两点的描述以本节为准。

## Update 2026-12-10

`app new` 收缩为核心骨架：不再生成 `Data` / `Database` 配置字段、pgx 数据层、空 `migrations/`、`sqlc.yaml` 或 `queries/`；`internal/data/data.go` 保留为最小装配缝；新增 `deploy/docker/<name>.Dockerfile` 与 Compose 的 `build:`；成功后在 `kratos-kit.toml` 追加 app 条目。数据库、sqlc、Redis、下游 client 由 `app component add` 安装；组件协议与元数据见 `0003-project-metadata-and-components.md`。编译产物不再固定归 `app new`：任何修改 proto 或装配缝的命令都负责重新生成并纳入回滚。

下面的文件集与说明以本节为准；未提及的部分继续有效。

`app new` 的模板内嵌在 kratos-kit 的 `internal/command/app/new/internal/templates`，不随 layout 分发；layout 保持纯净，`project new` 排除 `tools/kratos-kit/templates/**`。模板按四个输出根组织：

```text
internal/command/app/new/internal/templates/
  app/{base,service,interface}/**
  api/{{.Name}}/v1/{{.Name}}.proto.tmpl
  compose/{service,interface}.yml.tmpl
  docker/{service,interface}.Dockerfile.tmpl
```

`app/` → `app/<layer>/<name>/`，`api/` → `api/<name>/v1/`，`compose/` → `deploy/compose/services/<name>.yml`，`docker/` → `deploy/docker/<name>.Dockerfile`。`app/` 子树用 base + layer 叠加，同一相对输出路径由 layer 覆盖 base；`api/` 的层差异用模板条件表达；`compose/` 与 `docker/` 按层选文件。路径与内容都用 Go `text/template` 渲染，`.tmpl` 去掉，`.go` 输出过 gofmt；全部渲染成功后才写盘，目标输出根已存在即失败。

模板变量：`Name`、`PascalName`、`ProtoPkg`、`EnvPrefix`、`Module`、`GoVersion`、`Layer`、`IsService`、`IsInterface`、`HTTPPort`、`GRPCPort`、`ImagePrefix`。`Module` 与 `GoVersion` 从最近的 `go.mod` 读；`EnvPrefix` 由应用名派生（大写，`-` → `_`）。应用名匹配 `^[a-z][a-z0-9-]*$`，全局唯一；`gen` 删除 `--layer`。

文件集：

| 文件 | base | service | interface |
| --- | --- | --- | --- |
| `Makefile` | ✓ | | |
| `internal/conf/doc.go`、`internal/conf/validate.go` | ✓ | | |
| `internal/conf/helpers.go`（层的 timeout 方法） | | ✓ | ✓ |
| `internal/biz/biz.go`、`internal/biz/<name>.go` | ✓ | | |
| `internal/service/service.go`、`internal/service/<name>.go` | ✓ | | |
| `cmd/main.go`、`cmd/wire.go` | | ✓ | ✓ |
| `configs/config.yaml`（仅 server） | | ✓ | ✓ |
| `internal/conf/conf.proto`（Bootstrap / Server / 空 Data + 标记） | | ✓ | ✓ |
| `internal/data/data.go`（最小装配缝） | | ✓ | ✓ |
| `internal/server/server.go` | | ✓ | ✓ |
| `internal/server/grpc.go` / `http.go` | | ✓ | ✓ |
| `api/{{.Name}}/v1/{{.Name}}.proto` | | ✓ | ✓ |
| `api/{{.Name}}/v1/error_reason.proto`（纯枚举 `ErrorReason`，值 `<ENV_PREFIX>_UNSPECIFIED = 0`） | | ✓ | ✓ |
| `deploy/compose/services/{{.Name}}.yml`（含 `build:`） | | ✓ | ✓ |
| `deploy/docker/{{.Name}}.Dockerfile` | | ✓ | ✓ |
| `kratos-kit.toml` app 条目 | | ✓ | ✓ |

`internal/conf/helpers.go` 按层提供时长解析：service 是 `ServerGRPC.GRPCTimeout()`，interface 是 `ServerHTTP.HTTPTimeout()`；两层共用 `parseDur` 的层内副本。`Database.ConnLifetime()` 由 postgres 组件经 `conf-helpers` 装配缝追加到同一文件，helper 保持单文件、不按组件拆分（与 `conf_<component>.proto` 不同）。`cmd/main.go` 与 `cmd/wire.go` 保持按层模板：两层的传输依赖、`wireApp` 签名与组合根不同；核心签名是 `wireApp(*conf.Server, *slog.Logger)`，组件通过装配缝追加 `*conf.Data` 等参数。

`internal/service/<name>.go` 在 base 定义，两层都嵌入生成的 `v1.Unimplemented<PascalName>Server`：layout 的项目级 `buf.gen.yaml` 对 api 契约同时生成 Go / gRPC / HTTP，interface 层的 proto 也有 `_grpc.pb.go`，因此不需要按层 overlay。

骨架的配置与传输与 `app new` 模板保持一致：`conf.Bootstrap.Validate()` 用 protovalidate 执行 `conf.proto` 的 CEL；`conf.proto` 核心用扁平 `ServerGRPC` / `ServerHTTP`，`Data` 为空并由组件扩展；server 从 getter 取配置、调用层 timeout 方法、错误直接 `panic`，中间件含 `recovery.Recovery()` 与 `validationMiddleware()`；`validationMiddleware()` 定义在模板生成的 `internal/server/validation.go`，由 `app new` 拥有，layout 不再携带 `pkg/validation`。

与数据/API 归属（ticket #14）的对齐：

- 两层的 `internal/data/data.go` 都是 `app new` 用的最小装配缝：只定义 `Data`、`NewData`、`Close` 与 `ProviderSet`，带 `kratos-kit:` 标记；数据库、Redis、下游 client 的组装由组件写入，仓储/适配器由 `gen data` 写入。
- interface 的 `internal/conf/conf.proto` 与 `configs/config.yaml` 在 `app new` 时不含 `Data` / `Clients` 字段；`Data` 是空消息，`Clients` 与 endpoint 由 `grpc-client` 组件和 `gen data --downstream` 写入。
- `app new` 不创建 `biz/repo.go`：Repo 接口归 data，由 `gen data` 在首次建表/下游时创建。骨架的 `PingUsecase` 自包含，组合根（`cmd/main.go` 的 `newApp`）消费 `*data.Data`，让 `data.ProviderSet` 进入 wire 图而无需占位 Repo。

`app new` 用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成本单元的 `conf.pb.go`、`*.pb.go`、`wire_gen.go`，不引入 app 专用 buf 模板；`buf` / `wire` 预检，生成失败回滚。`sqlc.yaml`、`migrations/` 与 `queries/` 由 `app component add sqlc` 创建，不再延迟到 `gen data` 首次建表。

## Considered Options

- **layout 携带模板**：`project new` 复制、`app new` 读取 layout 的 `tools/kratos-kit/templates/`；可逐项目定制，但 layout 不再纯净，模板版本与 CLI 脱节。
- **manifest 驱动模板**：`templates/app.yaml` 声明 `src → dst`；灵活，但多一套格式、排序与校验，v1 不需要。
- **两套完整 service/interface 目录**：无叠加规则，但公共文件复制两份。
- **单目录 + 模板内条件**：无法优雅表达“某文件只在该层生成”，只能渲染空文件再删除。
- **app 专用 buf 模板**：可只跑 Go 插件；但模板与项目级出现差异，改为共享模板 + `--path`。
- **保留 `--layer` 与同名应用**：`api/<name>/v1` 与 Compose 片段无法按层消歧，proto 包也会冲突。

## Consequences

- layout 不再含应用模板；应用模板与组件目录的定制都随 kratos-kit 发布，项目不覆盖模板。
- `app new` / `app component add` 依赖 `buf` 与 `wire`；编译产物写入项目并提交。
- `app new` 不再生成 Data/DB/sqlc/migrations；这些由组件安装，`app list` / `app component` 依赖 `kratos-kit.toml`。
- 应用名全局唯一；`gen data <app>` / `gen api <app>` 直接按名字定位。
- layout 侧需要把 TS/OpenAPI 拆到 `buf.gen.client.yaml`，`make gen` 按 `app/interface/*` 生成 `--path` 列表；否则新 interface app 不会进入客户端产物。
- `project new` 的 golden 必须覆盖 `tools/kratos-kit/templates/**` 与 layout 自带的 `kratos-kit.toml` 不复制。
