package job

import (
	"context"
	"github.com/segmentio/kafka-go"
	"net/http"
	"net/http/httptest"
	"testing"
)

type messages struct {
	reader
	fetched, committed bool
}

func (m *messages) FetchMessage(context.Context) (kafka.Message, error) {
	if m.fetched {
		return kafka.Message{}, context.Canceled
	}
	m.fetched = true
	return kafka.Message{Value: []byte(`{"type":"UPDATE","table":"review_info","data":[{"review_id":"9007199254740993"}]}`)}, nil
}
func (m *messages) CommitMessages(context.Context, ...kafka.Message) error {
	m.committed = true
	return nil
}
func TestOffsetAfterIndex(t *testing.T) {
	for _, code := range []int{200, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "PUT" || r.URL.Path != "/9007199254740993" {
				t.Errorf("%s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(code)
		}))
		src := new(messages)
		worker := &JobWorker{src, &ESClient{server.URL + "/", server.Client()}}
		err := worker.Start(context.Background())
		server.Close()
		if src.committed != (code == 200) || (err == nil) != (code == 200) {
			t.Fatalf("status=%d committed=%t err=%v", code, src.committed, err)
		}
	}
}
