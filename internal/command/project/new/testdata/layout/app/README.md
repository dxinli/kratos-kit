# app

应用按类型分布在 `app/<layer>/<svc>/`：`service` 是只开 gRPC 的领域服务，`interface` 是只暴露 HTTP 的接入层。
用 `kratos-kit app new <name> --service|--interface` 生成骨架。
