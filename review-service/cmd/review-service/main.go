package main

import (
	"flag"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/registry"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/joho/godotenv"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-service/pkg/snowflake"
	"log/slog"
	"os"
	"path/filepath"
)

func newApp(logger *slog.Logger, gs *grpc.Server, hs *http.Server, r registry.Registrar) *kratos.App {
	return kratos.New(kratos.Name("review.service"), kratos.Logger(logger), kratos.Server(gs, hs), kratos.Registrar(r))
}
func main() {
	dir := flag.String("conf", "review-service/configs", "配置目录")
	flag.Parse()
	_ = godotenv.Load(".env")
	c := config.New(config.WithSource(file.NewSource(*dir)))
	defer c.Close()
	if err := c.Load(); err != nil {
		panic(err)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}
	bc.Data.Database.Source = os.Getenv("MYSQL_DSN")
	key := os.Getenv("JWT_SECRET")
	if key == "" || bc.Data.Database.Source == "" {
		panic("请在根目录 .env 配置 JWT_SECRET 和 MYSQL_DSN")
	}
	if os.Getenv("ENABLE_AI") == "true" {
		_ = godotenv.Load(filepath.Join(*dir, "..", ".env"))
		bc.Ai.ApiKey = os.Getenv("QWEN_API_KEY")
		bc.Data.SearchUrl = os.Getenv("REVIEW_SEARCH_URL")
	}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		bc.Data.Redis.Addr = addr
	}
	if err := snowflake.Init(bc.Snowflake.StartTime, bc.Snowflake.MachineId); err != nil {
		panic(err)
	}
	app, cleanup, err := wireApp(bc.Server, bc.Registry, bc.Data, bc.Ai, slog.Default(), []byte(key))
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
