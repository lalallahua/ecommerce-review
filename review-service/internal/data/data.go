package data

import (
	"github.com/google/wire"
	"github.com/lalallahua/ecommerce-review/review-service/internal/client/ai"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"log/slog"
)

var ProviderSet = wire.NewSet(NewData, NewReviewRepo, NewUserRepo, ai.NewAIClient)

type Data struct {
	db        *gorm.DB
	searchURL string
	redis     *redis.Client
	log       *slog.Logger
}

func NewData(c *conf.Data, log *slog.Logger) (*Data, func(), error) {
	db, err := gorm.Open(mysql.Open(c.Database.Source), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, nil, err
	}
	r := redis.NewClient(&redis.Options{Addr: c.Redis.Addr, ReadTimeout: c.Redis.ReadTimeout.AsDuration(), WriteTimeout: c.Redis.WriteTimeout.AsDuration()})
	return &Data{db: db, redis: r, log: log, searchURL: c.SearchUrl}, func() { r.Close(); pool.Close() }, nil
}
