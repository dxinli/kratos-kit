// Package conf 声明本接入单元的启动配置。
//
// 结构由同目录 conf.proto 生成（conf.pb.go），本包只放生成器表达不了的辅助：
// validate.go 承载 protovalidate 门禁，helpers.go 承载时长等字段解析。约定见 ADR-0016 /
// delivery-and-repo 的「配置」条：启动配置由 Kratos 一次读完，业务配置走
// platform 配置中心；secret 一律来自环境变量，不进 yaml。
package conf
