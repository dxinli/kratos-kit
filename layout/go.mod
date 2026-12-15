// module 路径与仓库一致；Go 版本取 Kratos v3 生成器要求的下限。
//
// PLAN-pre-01 锁定（2026-11-30）：
//   - github.com/go-kratos/kratos/v3 v3.0.0（2026-06-26 tag）
//   - protoc-gen-go-http 必须用 v3 线：github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3
//     v3.0.0-20260626125723-668db92c2c00（与 kratos v3.0.0 同 commit，668db92c2c00）
// 注释：Go 侧命令行工具的版本权威在 go.mod（ADR-0099）——
//   - 工具版本由 tool 指令下面对应的 require 行决定；它们在 indirect 块里，按 MVS 选中。
//   - protoc-gen-go-grpc 是独立 module，版本不跟 grpc 库走；protoc-gen-go 随 protobuf 库同版本；
//   - 升级单个工具用 `go get -tool <pkg>@<version>`，再跑 make gen 提交生成物；
//     不要用 `go get tool` 批量升级。
// 升级 Kratos 时 kratos/v3 与 protoc-gen-go-http/v3 必须一起动，否则生成代码的 import 会指向 v2。
module github.com/dxinli/layout

go 1.26.0

// 工具链版本唯一事实源：CI 用 go-version-file 读这一行，本地 make setup 校验实际选中的版本。
toolchain go1.27.4

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20260825204119-511051f7f437.2
	buf.build/go/protovalidate v1.4.1
	github.com/go-kratos/kratos/v3 v3.0.0
	github.com/google/wire v0.7.0
	github.com/jackc/pgx/v5 v5.13.0
	google.golang.org/genproto/googleapis/api v0.0.0-20260819154853-08b0e4226688
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

require (
	cel.dev/cel-go v0.33.2 // indirect
	cel.dev/expr v0.25.3 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3 v3.0.0-20260626125723-668db92c2c00 // indirect
	github.com/go-playground/form/v4 v4.3.0 // indirect
	github.com/google/subcommands v1.2.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/gorilla/mux v1.8.1 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/exp v0.0.0-20260820142414-ca536658362e // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260819154853-08b0e4226688 // indirect
	google.golang.org/grpc/cmd/protoc-gen-go-grpc v1.6.2 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

tool (
	github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3
	github.com/google/wire/cmd/wire
	google.golang.org/grpc/cmd/protoc-gen-go-grpc
	google.golang.org/protobuf/cmd/protoc-gen-go
)
