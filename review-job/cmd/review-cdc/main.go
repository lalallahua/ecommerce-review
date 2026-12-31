package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/segmentio/kafka-go"

	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-job/internal/data"
)

func main() {
	dir := flag.String("conf", "review-job/configs", "配置目录")
	serverID := flag.Uint("server-id", 18482, "MySQL 复制客户端唯一 ID")
	flag.Parse()
	_ = godotenv.Load(".env")
	bc, err := conf.Load(*dir)
	if err != nil {
		panic(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	writer := &kafka.Writer{
		Addr: kafka.TCP(bc.Kafka.Brokers...), Topic: bc.Kafka.Topic,
		RequiredAcks: kafka.RequireAll, Balancer: &kafka.Hash{}, BatchTimeout: 10 * time.Millisecond,
	}
	err = data.StreamReviews(ctx, os.Getenv("MYSQL_CDC_DSN"), uint32(*serverID), writer)
	writer.Close()
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("review-cdc stopped", "error", err)
		os.Exit(1)
	}
}
