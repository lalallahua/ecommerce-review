package job

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
)

type reader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}
type JobWorker struct {
	source reader
	es     *ESClient
}

func NewJobWorker(r *kafka.Reader, es *ESClient) *JobWorker { return &JobWorker{r, es} }
func NewKafkaReader(c *conf.Kafka) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{Brokers: c.Brokers, GroupID: c.GroupId, Topic: c.Topic})
}

type ESClient struct {
	endpoint string
	http     *http.Client
}

func NewESClient(c *conf.Elasticsearch) *ESClient {
	return &ESClient{strings.TrimRight(c.Addresses[0], "/") + "/" + url.PathEscape(c.Index) + "/_doc/", &http.Client{Timeout: 10 * time.Second}}
}
func (w *JobWorker) Start(ctx context.Context) error {
	for {
		msg, err := w.source.FetchMessage(ctx)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = w.es.apply(ctx, msg.Value); err != nil {
			return fmt.Errorf("partition %d offset %d: %w", msg.Partition, msg.Offset, err)
		}
		if err = w.source.CommitMessages(ctx, msg); err != nil {
			return err
		}
	}
}
func (w *JobWorker) Stop(context.Context) error { return w.source.Close() }

// Canal FlatMessage 的字段值为字符串或 null。仅将检索需要的列写入索引。
type reviewDocument struct {
	ID           string  `json:"review_id"`
	StoreID      string  `json:"store_id"`
	OrderID      string  `json:"order_id"`
	Anonymous    string  `json:"anonymous"`
	Content      string  `json:"content"`
	Score        string  `json:"score"`
	ServiceScore string  `json:"service_score"`
	ExpressScore string  `json:"express_score"`
	Status       string  `json:"status"`
	HasReply     string  `json:"has_reply"`
	DeleteAt     *string `json:"delete_at,omitempty"`
}

func (c *ESClient) apply(ctx context.Context, body []byte) error {
	var event struct {
		Type  string
		Table string
		IsDDL bool
		Data  []reviewDocument
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return err
	}
	if event.IsDDL || event.Table != "review_info" {
		return nil
	}
	switch event.Type {
	case "INSERT", "UPDATE", "DELETE":
	default:
		return fmt.Errorf("unsupported event %q", event.Type)
	}
	for _, row := range event.Data {
		method := http.MethodPut
		var doc []byte
		if event.Type == "DELETE" || row.DeleteAt != nil {
			method = http.MethodDelete
		} else {
			doc, _ = json.Marshal(row)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.endpoint+url.PathEscape(row.ID), bytes.NewReader(doc))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if method == http.MethodDelete && resp.StatusCode == 404 {
			continue
		}
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("index review %s: %s", row.ID, resp.Status)
		}
	}
	return nil
}
