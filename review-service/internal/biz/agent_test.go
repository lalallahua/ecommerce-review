package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lalallahua/ecommerce-review/review-service/internal/client/ai"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
)

type modelRequest struct {
	Tools []struct {
		Function struct {
			Name       string
			Parameters struct{ Properties map[string]any }
		}
	}
	Messages []struct {
		Role       string
		Content    string
		ToolCallID string `json:"tool_call_id"`
	}
	Format struct{ Type string } `json:"response_format"`
}

func testAI(t *testing.T, respond func(modelRequest) any) *ai.AIClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req modelRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		msg, _ := json.Marshal(respond(req))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":%s,"finish_reason":"stop"}]}`, msg)
	}))
	t.Cleanup(server.Close)
	client, err := ai.NewAIClient(&conf.AI{ApiKey: "test", Model: "test", BaseUrl: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

type toolRepo struct{ stubRepo }

func (r *toolRepo) ListReviews(_ context.Context, p *ListReviewsParam) ([]*Review, error) {
	r.filter = *p
	return []*Review{{ReviewID: 9007199254740993, UserID: 9, OrderID: 88, Anonymous: true, Content: "陶瓷杯", Status: Published, PicInfo: "private"}}, nil
}

func TestAgentNativeTools(t *testing.T) {
	repo := new(toolRepo)
	client := testAI(t, func(req modelRequest) any {
		last := req.Messages[len(req.Messages)-1]
		if last.Role == "tool" {
			if last.ToolCallID != "call_123" || !strings.Contains(last.Content, `"reviewID":"9007199254740993"`) || strings.Contains(last.Content, "private") || strings.Contains(strings.ToLower(last.Content), "userid") {
				t.Errorf("tool reply: %+v", last)
			}
			return map[string]string{"role": "assistant", "content": "陶瓷杯包装很好"}
		}
		if last.Content == "追问" {
			if len(req.Messages) != 4 || req.Messages[2].Content != "陶瓷杯包装很好" {
				t.Errorf("history %+v", req.Messages)
			}
			return map[string]string{"role": "assistant", "content": "上一轮的总结"}
		}
		if len(req.Messages) != 2 {
			t.Errorf("unexpected history %+v", req.Messages)
		}
		if last.Content == "其他用户" {
			return map[string]string{"role": "assistant", "content": "新会话"}
		}
		for _, def := range req.Tools {
			if def.Function.Name == "ListMyReviews" || def.Function.Parameters.Properties["storeID"] != nil {
				t.Errorf("merchant scope: %+v", def)
			}
		}
		return json.RawMessage(`{"role":"assistant","tool_calls":[{"id":"call_123","type":"function","function":{"name":"SearchReviews","arguments":"{\"keyword\":\"陶瓷杯\",\"minScore\":4}"}}]}`)
	})
	agent := NewAgentUsecase(client, NewReviewUsecase(repo, client))
	result, err := agent.Process(as(Merchant), "demo", "本店四星及以上的陶瓷杯评价")
	if err != nil {
		t.Fatal(err)
	}
	if result.FinalAnswer != "陶瓷杯包装很好" || result.ToolCall.ToolName != "SearchReviews" || len(result.ReviewIDs) != 1 || result.ReviewIDs[0] != "9007199254740993" {
		t.Fatal(result)
	}
	p := repo.filter
	if p.StoreID != 12 || p.Status != Published || !p.UseIndex || p.MinScore != 4 || p.Keyword != "陶瓷杯" {
		t.Fatal(p)
	}
	if _, err := agent.Process(as(Merchant), "demo", "追问"); err != nil {
		t.Fatal(err)
	}
	other := as(Customer)
	u, _ := userFromContext(other)
	u.UserID = 42
	if _, err := agent.Process(other, "demo", "其他用户"); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]string{"ListMyReviews": "{}", "SearchReviews": `{"storeID":"9007199254740993"}`, "ListReviewByStoreID": `{"storeID":123}`} {
		if _, err := agent.CallTool(as(Merchant), name, args, ""); err != ErrForbidden {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestModerationDecisions(t *testing.T) {
	for _, tc := range []struct {
		output string
		status int32
	}{
		{`{"decision":"approve","reason":"真实差评"}`, Published},
		{`{"decision":"reject","reason":"推广引流"}`, Rejected},
		{`{"decision":"manual"}`, 0},
		{`{"decision":"reject"}`, 0},
		{`{"decision":"unknown"}`, 0},
		{"是", 0},
	} {
		t.Run(tc.output, func(t *testing.T) {
			client := testAI(t, func(req modelRequest) any {
				if req.Format.Type != "json_object" || req.Messages[0].Role != "system" || req.Messages[1].Content != "用户原文" {
					t.Error(req)
				}
				return map[string]string{"role": "assistant", "content": tc.output}
			})
			repo := new(stubRepo)
			NewReviewUsecase(repo, client).moderate(42, "用户原文")
			if repo.audit.Status != tc.status || (tc.status != 0 && (repo.audit.OpUser != "AI" || repo.audit.ReviewID != 42 || repo.audit.OpReason == "")) {
				t.Fatal(repo.audit)
			}
		})
	}
	doc := document(&Review{Status: Rejected, Content: "不应复述的广告"})
	if doc.Content != "" {
		t.Fatal(doc)
	}
}
