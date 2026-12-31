//go:build integration

package job

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
)

// TestCanalSearch 只写 MySQL，通过 ES 搜索验证整个异步链路。
func TestCanalSearch(t *testing.T) {
	_ = godotenv.Load("../../../.env")
	db, err := sql.Open("mysql", os.Getenv("MYSQL_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := time.Now().UnixNano()
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	const remove = "DELETE FROM review_info WHERE review_id = ?"
	exec("INSERT INTO review_info (review_id, order_id, content, score, anonymous, user_id) VALUES (?, ?, '包装完好', 5, 1, 123)", id, id)
	defer exec(remove, id)
	waitForSearch(t, id, "", "10")
	t.Logf("INSERT %d", id)
	exec("UPDATE review_info SET status = 20, content = '蓝色杯子包装完好' WHERE review_id = ?", id)
	waitForSearch(t, id, `,{"match_phrase":{"content":"蓝色杯子"}},{"range":{"score":{"gte":4}}},{"term":{"status":20}}`, "20")
	t.Log("UPDATE, Chinese phrase and score filter")
	exec("UPDATE review_info SET delete_at = NOW() WHERE review_id = ?", id)
	waitForSearch(t, id, "", "")
	exec("UPDATE review_info SET delete_at = NULL WHERE review_id = ?", id)
	waitForSearch(t, id, "", "20")
	t.Log("soft delete and restore")
	exec(remove, id)
	waitForSearch(t, id, "", "")
	t.Log("DELETE")
}

func waitForSearch(t *testing.T, id int64, filters, status string) {
	t.Helper()
	body := fmt.Sprintf(`{"query":{"bool":{"filter":[{"ids":{"values":["%d"]}}%s]}}}`, id, filters)
	client := http.Client{Timeout: 5 * time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		res, err := client.Post("http://127.0.0.1:9200/review/_search", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Hits struct {
				Hits []struct {
					Source map[string]string `json:"_source"`
				}
			}
		}
		err = json.NewDecoder(res.Body).Decode(&result)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("search: %s %v", res.Status, err)
		}
		hits := result.Hits.Hits
		if status == "" && len(hits) == 0 {
			return
		}
		if len(hits) == 1 && hits[0].Source["status"] == status {
			if _, ok := hits[0].Source["user_id"]; ok {
				t.Fatal("anonymous author present in search index")
			}
			return
		}
	}
	t.Fatalf("review %d: timeout waiting for status %q", id, status)
}
