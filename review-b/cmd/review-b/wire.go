//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"github.com/lalallahua/ecommerce-review/review-b/internal/biz"
	"github.com/lalallahua/ecommerce-review/review-b/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-b/internal/data"
	"github.com/lalallahua/ecommerce-review/review-b/internal/server"
	"github.com/lalallahua/ecommerce-review/review-b/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(*conf.Server, *conf.Registry, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
