# 仓库公共变量：由根 Makefile 第一个 include，各分类规则依赖这个顺序；单元侧由 Makefile.svc include。
SHELL := /bin/bash

# 仓库根目录（script/make-rules/common.mk → 根）。
COMMON_SELF_DIR := $(dir $(lastword $(MAKEFILE_LIST)))
ROOT_DIR ?= $(abspath $(COMMON_SELF_DIR)/../..)

# 构建产物只落 _output，清理只需要删一个目录。
OUTPUT_DIR ?= $(ROOT_DIR)/_output
$(shell mkdir -p $(OUTPUT_DIR))

# 应用单元：app/service 与 app/admin（gRPC 领域服务）以及 app/interface（接入层），通配自动发现。
APP_DIRS := $(wildcard $(ROOT_DIR)/app/service/*/) $(wildcard $(ROOT_DIR)/app/admin/*/) $(wildcard $(ROOT_DIR)/app/interface/*/)
UNITS := $(notdir $(patsubst %/,%,$(APP_DIRS)))

# 按单元名查找所在目录：$ d=$(call APP_DIR_FOR,orders)
APP_DIR_FOR = $(filter %/$(1)/,$(APP_DIRS))

GO ?= go

# 本地环境文件：ENV=dev（默认）/ci/... 选择 .env.<env>；由 deploy/run 脚本加载导出。
ENV ?= dev
ENV_FILE ?= $(ROOT_DIR)/.env.$(ENV)

ifndef V
MAKEFLAGS += --no-print-directory
endif
