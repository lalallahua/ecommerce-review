package job

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lalallahua/ecommerce-review/review-job/internal/conf"
	"github.com/segmentio/kafka-go"
	"net/http"
	"net/url"
	"strings"
	"time"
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

// 消费 Canal 全行事件。按 review_id 覆盖写入，允许同一消息重放。
func (c *ESClient) apply(ctx context.Context, body []byte) error {
	var event struct {
		Type  string
		Table string
		IsDDL bool
		Data  []json.RawMessage
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return err
	}
	if event.IsDDL || event.Table != "review_info" {
		return nil
	}
	method := http.MethodPut
	switch event.Type {
	case "INSERT", "UPDATE":
	case "DELETE":
		method = http.MethodDelete
	default:
		return fmt.Errorf("unsupported event %q", event.Type)
	}
	for _, row := range event.Data {
		var v struct {
			ID json.Number `json:"review_id"`
		}
		if err := json.Unmarshal(row, &v); err != nil {
			return err
		}
		if _, err := v.ID.Int64(); err != nil {
			return err
		}
		if method == http.MethodDelete {
			row = nil
		}
		req, err := http.NewRequestWithContext(ctx, method, c.endpoint+v.ID.String(), bytes.NewReader(row))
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
			return fmt.Errorf("index review %s: %s", v.ID, resp.Status)
		}
	}
	return nil
}
