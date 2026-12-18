# app

应用按类型分布在 `app/<layer>/<svc>/`：`service` 与 `admin` 是只开 gRPC 的领域服务，`interface` 是只暴露 HTTP 的接入层。
用 `kratos-kit app new <name> --service|--admin|--interface` 生成骨架；`admin` 的骨架、端口与组件能力与 `service` 一致，仅输出到 `app/admin/<svc>`。
