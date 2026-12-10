# 应用模板契约

`app new` 的模板内嵌在 kratos-kit 的 `internal/app/templates`，不随 layout 分发；layout 保持纯净，`new` 排除 `tools/kratos-kit/templates/**`。模板按三个输出根组织：

```text
internal/app/templates/
  app/{base,service,interface}/**
  api/{{.Name}}/v1/{{.Name}}.proto.tmpl
  compose/{service,interface}.yml.tmpl
```

`app/` → `app/<layer>/<name>/`，`api/` → `api/<name>/v1/`，`compose/` → `deploy/compose/services/<name>.yml`。`app/` 子树用 base + layer 叠加，同一相对输出路径由 layer 覆盖 base；`api/` 的层差异用模板条件表达；`compose/` 按层选文件。路径与内容都用 Go `text/template` 渲染，`.tmpl` 去掉，`.go` 输出过 gofmt；全部渲染成功后才写盘，目标输出根已存在即失败。

模板变量：`Name`、`PascalName`、`ProtoPkg`、`EnvPrefix`、`Module`、`Layer`、`IsService`、`IsInterface`、`HTTPPort`、`GRPCPort`、`ImagePrefix`。`Module` 从最近的 `go.mod` 读；`EnvPrefix` 由应用名派生（大写，`-` → `_`）。应用名匹配 `^[a-z][a-z0-9-]*$`，全局唯一；`gen` 删除 `--layer`。

文件集：

| 文件 | base | service | interface |
| --- | --- | --- | --- |
| `Makefile` | ✓ | | |
| `internal/conf/doc.go`、`internal/conf/validate.go` | ✓ | | |
| `internal/conf/helpers.go`（层的 timeout 方法） | | ✓ | ✓ |
| `internal/biz/biz.go`、`internal/biz/<name>.go` | ✓ | | |
| `internal/service/service.go`、`internal/service/<name>.go` | ✓ | | |
| `cmd/main.go`、`cmd/wire.go` | | ✓ | ✓ |
| `configs/config.yaml` | | ✓ | ✓ |
| `internal/conf/conf.proto` | | ✓ | ✓ |
| `internal/data/data.go` | | ✓ | ✓ |
| `internal/server/server.go` | | ✓ | ✓ |
| `internal/server/grpc.go` / `http.go` | | ✓ | ✓ |
| `api/{{.Name}}/v1/{{.Name}}.proto` | | ✓ | ✓ |
| `deploy/compose/services/{{.Name}}.yml` | | ✓ | ✓ |
| 空 `migrations/` | | ✓ | |

`internal/conf/helpers.go` 按层提供时长解析：service 是 `ServerGRPC.GRPCTimeout()` 与 `Database.ConnLifetime()`，interface 是 `ServerHTTP.HTTPTimeout()`；两层共用 `parseDur` 的层内副本。`cmd/main.go` 与 `cmd/wire.go` 保持按层模板：两层的传输依赖、`wireApp` 签名与组合根不同，按层表达比在共享模板里堆条件更直接。

`internal/service/<name>.go` 在 base 定义，两层都嵌入生成的 `v1.Unimplemented<PascalName>Server`：layout 的项目级 `buf.gen.yaml` 对 api 契约同时生成 Go / gRPC / HTTP，interface 层的 proto 也有 `_grpc.pb.go`，因此不需要按层 overlay。

骨架的配置与传输与 layout 参考应用保持一致：`conf.Bootstrap.Validate()` 用 protovalidate 执行 `conf.proto` 的 CEL；`conf.proto` 用扁平 `ServerGRPC` / `ServerHTTP` / `Database`；server 从 getter 取配置、调用层 timeout 方法、错误直接 `panic`，中间件含 `recovery.Recovery()` 与 `pkg/validation.Middleware()`。

与数据/API 归属（ticket #14）的对齐：

- interface 层的 `internal/data/data.go` 是 `app new` 用的最小组装文件：只定义 `Data`、`NewData` 与 `ProviderSet`；真实的下游/客户端组装由 `gen data` 写入。子 ticket #14 的“不生成 `Data`”指 conf/config 的 `Data` 字段，不是这个最小数据组装。
- interface 的 `internal/conf/conf.proto` 与 `configs/config.yaml` 仍不含 `Data` / `Clients` 字段，它们归 `gen data`。
- `app new` 不创建 `biz/repo.go`：Repo 接口归 data，由 `gen data` 在首次建表/下游时创建。骨架的 `PingUsecase` 自包含，组合根（`cmd/main.go` 的 `newApp`）消费 `*data.Data`，让 `data.ProviderSet` 进入 wire 图而无需占位 Repo。

`app new` 用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成本单元的 `conf.pb.go`、`*.pb.go`、`wire_gen.go`，不引入 app 专用 buf 模板；`buf` / `wire` 预检，生成失败回滚。`sqlc.yaml` 与 `queries/` 延迟到 `gen data` 首次建表。

## Considered Options

- **layout 携带模板**：`new` 复制、`app new` 读取 layout 的 `tools/kratos-kit/templates/`；可逐项目定制，但 layout 不再纯净，模板版本与 CLI 脱节。
- **manifest 驱动模板**：`templates/app.yaml` 声明 `src → dst`；灵活，但多一套格式、排序与校验，v1 不需要。
- **两套完整 service/interface 目录**：无叠加规则，但公共文件复制两份。
- **单目录 + 模板内条件**：无法优雅表达“某文件只在该层生成”，只能渲染空文件再删除。
- **app 专用 buf 模板**：可只跑 Go 插件；但模板与项目级出现差异，改为共享模板 + `--path`。
- **保留 `--layer` 与同名应用**：`api/<name>/v1` 与 Compose 片段无法按层消歧，proto 包也会冲突。

## Consequences

- layout 不再含应用模板；模板定制需要升级 kratos-kit，而不是改项目。
- `app new` 依赖 `buf` 与 `wire`；编译产物写入项目并提交。
- 应用名全局唯一；`gen data <app>` / `gen api <app>` 直接按名字定位。
- layout 侧需要把 TS/OpenAPI 拆到 `buf.gen.client.yaml`，`make gen` 按 `app/interface/*` 生成 `--path` 列表；否则新 interface app 不会进入客户端产物。
- `new` 的 golden 必须覆盖 `tools/kratos-kit/templates/**` 不复制。
