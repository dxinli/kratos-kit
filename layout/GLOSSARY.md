# GLOSSARY

本项目使用的结构与文档术语。

## 应用层（layer）

Kratos 的应用类型分类：`interface`、`service`、`admin`、`job`、`task`。`app/<layer>/<svc>` 的第一级目录；本项目当前使用 `interface`、`service`、`admin`。`admin` 经 `kratos-kit app new <name> --admin` 生成，目录为 `app/admin/<svc>`，元数据 `layer = "admin"`；除目录与层名外与 `service` 完全一致（同 gRPC 骨架、同端口、同组件与生成流程）。按职责区分：`admin` 面向运营侧，通常数据权限更高、隔离要求更高。

## 下游

接入层出站调用的目标服务边界，按 RPC service 计数。

## 应用单元

`app/<layer>/<svc>` 下的一个目录；目录名同时是二进制名、配置包前缀与 Makefile 目标后缀。

## 设计文档

`docs/spec/` 中的当前事实与设计，描述系统或流程“是什么、为什么、在哪里”，用陈述句并链接唯一事实源；
不承载规范性“必须/禁止”，规范性内容链接到约束。**避免**：架构规范、技术方案。

## 约束

`docs/agents/rules/` 中的可判定规范条目，描述“必须/禁止/数值策略”及作用范围，带稳定编号；是规范性要求的唯一正文。
**避免**：设计文档、规范文档。

## 决策记录

`docs/adr/` 中按时间记录、难以回退的架构或工程决策及取舍；记录当时理由，不随实现变化改写。
**避免**：变更日志、设计文档。
