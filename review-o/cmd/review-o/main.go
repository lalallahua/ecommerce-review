package main

import (
	"flag"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/lalallahua/ecommerce-review/review-o/internal/conf"
	"log/slog"
)

func newApp(logger *slog.Logger, gs *grpc.Server, hs *http.Server) *kratos.App {
	return kratos.New(kratos.Name("review-o"), kratos.Logger(logger), kratos.Server(gs, hs))
}
func main() {
	dir := flag.String("conf", "review-o/configs", "配置目录")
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
	app, cleanup, err := wireApp(bc.Server, bc.Registry, slog.Default())
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
