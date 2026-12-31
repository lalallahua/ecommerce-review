package data

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
)

type clauseMap = map[string]any

func searchBody(p *biz.ListReviewsParam) []byte {
	filters := []clauseMap{{"match_phrase": clauseMap{"content": p.Keyword}}}
	if p.StoreID != 0 {
		filters = append(filters, clauseMap{"term": clauseMap{"store_id": strconv.FormatInt(p.StoreID, 10)}})
	}
	if p.Status != 0 {
		filters = append(filters, clauseMap{"term": clauseMap{"status": p.Status}})
	}
	if p.MinScore > 0 {
		filters = append(filters, clauseMap{"range": clauseMap{"score": clauseMap{"gte": p.MinScore}}})
	}
	if p.MaxScore > 0 {
		filters = append(filters, clauseMap{"range": clauseMap{"score": clauseMap{"lte": p.MaxScore}}})
	}
	dir := "desc"
	if strings.EqualFold(p.SortOrder, "asc") {
		dir = "asc"
	}
	order := []clauseMap{{"review_id": dir}}
	if p.SortBy == "score" {
		order = append([]clauseMap{{"score": dir}}, order...)
	}
	body, _ := json.Marshal(clauseMap{
		"_source": false, "from": int(p.Page-1) * int(p.Size), "size": p.Size, "sort": order,
		"query": clauseMap{"bool": clauseMap{"filter": filters}},
	})
	return body
}

func (r *reviewRepo) search(ctx context.Context, p *biz.ListReviewsParam) ([]*biz.Review, error) {
	unavailable := errors.ServiceUnavailable("SEARCH_FAILED", "评价索引暂时不可用")
	url := strings.TrimRight(r.data.searchURL, "/") + "/_search"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(searchBody(p)))
	if err != nil {
		return nil, unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 4 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	var hits struct {
		Hits struct {
			Hits []struct {
				ID string `json:"_id"`
			}
		}
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&hits) != nil {
		return nil, unavailable
	}
	ids := make([]string, len(hits.Hits.Hits))
	for i, hit := range hits.Hits.Hits {
		ids[i] = hit.ID
	}
	if len(ids) == 0 {
		return nil, nil
	}
	// 索引异步更新，仅从 MySQL 读取当前仍可见的评价和最新回复。
	return r.queryReviews(ctx, p, ids)
}
