package data

import (
	"context"
	"encoding/json"
	"fmt"
	lru "github.com/hashicorp/golang-lru"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
	"golang.org/x/sync/singleflight"
	"sync/atomic"
	"time"
)

type reviewRepo struct {
	data                            *Data
	local                           *lru.Cache
	group                           singleflight.Group
	generation                      atomic.Int64
	localHits, redisHits, mysqlHits atomic.Int64
}
type entry struct {
	payload []byte
	until   time.Time
}

func NewReviewRepo(d *Data) (biz.ReviewRepo, error) {
	c, err := lru.New(512)
	r := &reviewRepo{data: d, local: c}
	r.generation.Store(time.Now().UnixNano())
	return r, err
}

// 单实例下写入成功后切换版本，正在加载的旧页只能回填到旧键。
func (r *reviewRepo) changed(err error) error {
	if err == nil {
		r.generation.Add(1)
	}
	return err
}
func (r *reviewRepo) ListReviews(ctx context.Context, p *biz.ListReviewsParam) ([]*biz.Review, error) {
	// 匿名评价在索引中不含作者 ID，个人检索直接使用 MySQL。
	if p.UseIndex && p.UserID == 0 && r.data.searchURL != "" {
		return r.search(ctx, p)
	}
	params, _ := json.Marshal(p)
	key := fmt.Sprintf("review:page:%d:%s", r.generation.Load(), params)
	var raw []byte
	if v, ok := r.local.Get(key); ok && time.Now().Before(v.(entry).until) {
		raw = v.(entry).payload
		r.localHits.Add(1)
	} else {
		v, err, _ := r.group.Do(key, func() (any, error) {
			b, err := r.data.redis.Get(ctx, key).Bytes()
			if err == nil {
				r.redisHits.Add(1)
			} else {
				rows, err := r.queryReviews(ctx, p, nil)
				if err != nil {
					return nil, err
				}
				r.mysqlHits.Add(1)
				b, err = json.Marshal(rows)
				if err != nil {
					return nil, err
				}
				r.data.redis.Set(ctx, key, b, time.Minute)
			}
			r.local.Add(key, entry{b, time.Now().Add(5 * time.Second)})
			return b, nil
		})
		if err != nil {
			return nil, err
		}
		raw = v.([]byte)
	}
	// 每次返回独立对象，匿名脱敏不会修改其他请求的缓存。
	var rows []*biz.Review
	err := json.Unmarshal(raw, &rows)
	return rows, err
}
func (r *reviewRepo) GetCacheStats() (int64, int64, int64, int64) {
	l, d, m := r.localHits.Load(), r.redisHits.Load(), r.mysqlHits.Load()
	return l, d, m, l + d + m
}
func (r *reviewRepo) ResetCacheStats() {
	r.localHits.Store(0)
	r.redisHits.Store(0)
	r.mysqlHits.Store(0)
}
