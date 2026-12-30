//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-service/internal/data"
	"github.com/lalallahua/ecommerce-review/review-service/internal/server"
	"github.com/lalallahua/ecommerce-review/review-service/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(*conf.Server, *conf.Registry, *conf.Data, *conf.AI, *slog.Logger, []byte) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
