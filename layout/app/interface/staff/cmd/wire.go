//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"github.com/dxinli/layout/app/interface/staff/internal/biz"
	"github.com/dxinli/layout/app/interface/staff/internal/conf"
	"github.com/dxinli/layout/app/interface/staff/internal/data"
	"github.com/dxinli/layout/app/interface/staff/internal/server"
	"github.com/dxinli/layout/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(*conf.Server, *conf.Clients, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
