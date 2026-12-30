// Command seed populates a local demo database. Run once after loading review.sql.
package main

import (
	"context"
	"fmt"
	"github.com/joho/godotenv"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-service/internal/data"
	"github.com/lalallahua/ecommerce-review/review-service/pkg/snowflake"
	"log"
	"log/slog"
	"os"
)

func main() {
	_ = godotenv.Load(".env")
	password := os.Getenv("DEMO_PASSWORD")
	if len(password) < 8 {
		log.Fatal("set DEMO_PASSWORD (8-32 characters)")
	}
	if err := snowflake.Init("2026-12-01", 2); err != nil {
		log.Fatal(err)
	}
	cfg := &conf.Data{Database: &conf.Data_Database{Source: os.Getenv("MYSQL_DSN")}, Redis: &conf.Data_Redis{}}
	d, cleanup, err := data.NewData(cfg, slog.Default())
	if err != nil {
		log.Fatal(err)
	}
	defer cleanup()
	users := data.NewUserRepo(d, nil)
	for _, role := range []string{biz.Merchant, biz.Customer, biz.Reviewer} {
		err := users.Register(context.Background(), &biz.User{Username: "demo_" + role, Role: role, Password: password, Email: role + "@example.com"})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("created demo_" + role)
	}
}
