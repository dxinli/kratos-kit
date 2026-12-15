# GLOSSARY

本脚手架使用的结构术语。

## 接入层 / BFF

`app/interface/<svc>`：只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换；不直连数据库、不跑迁移。

## 领域服务

`app/service/<svc>`：只开 gRPC，持有业务规则与数据权威；通过 `internal/data` 访问 PG 与下游。

## 下游

接入层出站调用的目标服务边界，按 RPC service 计数。

## 应用单元

`app/<layer>/<svc>` 下的一个目录；目录名同时是二进制名、配置包前缀与 Makefile 目标后缀。
