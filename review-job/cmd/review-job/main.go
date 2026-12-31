package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/go-kratos/kratos/v3"
	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-job/internal/job"
)

func newApp(logger *slog.Logger, worker *job.JobWorker) *kratos.App {
	return kratos.New(kratos.Name("review-job"), kratos.Logger(logger), kratos.Server(worker))
}
func main() {
	dir := flag.String("conf", "review-job/configs", "配置目录")
	flag.Parse()
	bc, err := conf.Load(*dir)
	if err != nil {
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
