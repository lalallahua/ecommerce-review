package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-job/internal/job"
)

func newApp(logger *slog.Logger, worker *job.JobWorker) *kratos.App {
	return kratos.New(kratos.Name("review-job"), kratos.Logger(logger), kratos.Server(worker))
}
func main() {
	dir := flag.String("conf", "review-job/configs", "配置目录")
	flag.Parse()
	c := config.New(config.WithSource(file.NewSource(*dir)))
	defer c.Close()
	if err := c.Load(); err != nil {
		panic(err)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}
	app, err := wireApp(bc.Kafka, bc.Elasticsearch, slog.Default())
	if err != nil {
		panic(err)
	}

	if err := app.Run(); err != nil {
		slog.Error("review-job stopped", "error", err)
		os.Exit(1)
	}
}
