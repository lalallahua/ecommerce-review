package data

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-mysql-org/go-mysql/mysql"
	"github.com/go-mysql-org/go-mysql/replication"
	"github.com/segmentio/kafka-go"
)

type capture struct {
	batch []kafka.Message
	err   error
}

func (c *capture) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	c.batch = msgs
	return c.err
}

func TestCommitAfterKafkaAck(t *testing.T) {
	sink := &capture{err: errors.New("broker unavailable")}
	s := reviewStream{
		writer: sink, checkpoint: filepath.Join(t.TempDir(), "offset.json"),
		columns: []string{"review_id", "content", "user_id", "anonymous", "delete_at"},
	}
	pos := checkpoint{Position: mysql.Position{Name: "binlog.000001", Pos: 4}}
	if err := s.save(pos); err != nil {
		t.Fatal(err)
	}
	s.enqueue("UPDATE", []any{int64(9007199254740993), "中文", 12, int8(1), nil})
	s.enqueue("UPDATE", []any{int64(9), "已删除", 13, int8(0), "2026-10-01"})
	xid := &replication.BinlogEvent{Header: &replication.EventHeader{LogPos: 500}, Event: &replication.XIDEvent{}}
	for _, want := range []uint32{4, 500} {
		if err := s.consume(t.Context(), &pos, xid); !errors.Is(err, sink.err) {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(s.checkpoint)
		if err != nil {
			t.Fatal(err)
		}
		var saved checkpoint
		if err := json.Unmarshal(raw, &saved); err != nil || saved.Pos != want {
			t.Fatalf("checkpoint %s, want %d", raw, want)
		}
		sink.err = nil
	}
	if len(sink.batch) != 2 || string(sink.batch[0].Key) != "9007199254740993" {
		t.Fatalf("unexpected batch %v", sink.batch)
	}
	var event change
	if err := json.Unmarshal(sink.batch[0].Value, &event); err != nil {
		t.Fatal(err)
	}
	if row := event.Data[0]; row["user_id"] != "" || row["content"] != "中文" {
		t.Fatal(row)
	}
	if err := json.Unmarshal(sink.batch[1].Value, &event); err != nil || event.Type != "DELETE" {
		t.Fatalf("soft delete: %s", sink.batch[1].Value)
	}
}
