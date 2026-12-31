package data

import (
	"encoding/json"
	"fmt"

	"github.com/segmentio/kafka-go"
)

// 与 Canal JSON 共用消费协议。只投递搜索所需字段，ID 始终是十进制字符串。
type change struct {
	Table string              `json:"table"`
	Type  string              `json:"type"`
	Data  []map[string]string `json:"data"`
}

func (s *reviewStream) enqueue(op string, row []any) {
	doc := make(map[string]string)
	for i, column := range s.columns {
		switch column {
		case "review_id", "store_id", "order_id", "user_id", "anonymous", "content",
			"score", "service_score", "express_score", "status", "has_reply":
			// SQL 快照中的文本是 []byte，binlog 中是 string。
			if b, ok := row[i].([]byte); ok {
				doc[column] = string(b)
			} else {
				doc[column] = fmt.Sprint(row[i])
			}
		case "delete_at":
			if row[i] != nil {
				op = "DELETE"
			}
		}
	}
	if doc["anonymous"] == "1" {
		delete(doc, "user_id")
	}
	id := doc["review_id"]
	if op == "DELETE" {
		doc = map[string]string{"review_id": id}
	}
	value, _ := json.Marshal(change{"review_info", op, []map[string]string{doc}})
	s.pending = append(s.pending, kafka.Message{Key: []byte(id), Value: value})
}
