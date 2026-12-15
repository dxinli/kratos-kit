// Package pkg 存放跨服务复用的机制代码（不含业务、不 import app/*）。
//
// 当前为空：骨架期唯一的通用启动器 pkg/bootstrap 已删除——生成器模板的
// cmd/main.go 自带 conf + wire + kratos.New，再留一套通用启动机制会漂移。
// 新的共享机制（如统一中间件、加解密、时钟）放进来时一并更新
// docs/agents/rules/delivery-and-repo.md 的目录约定。
package pkg
