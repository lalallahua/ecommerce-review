//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-job/internal/job"
)

func wireApp(*conf.Kafka, *conf.Elasticsearch, *slog.Logger) (*kratos.App, error) {
	panic(wire.Build(job.ProviderSet, newApp))
}
