package biz

import "testing"

func TestModelToolArguments(t *testing.T) {
	for _, raw := range []string{
		`{"tool_call":{"tool_name":"GetReview","arguments":{"reviewID":"9007199254740993"}}}`,
		`{"tool_call":{"tool_name":"GetReview","arguments":"{\"reviewID\":\"9007199254740993\"}"}}`,
	} {
		result, err := parseLLMResponse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if result.ToolCall == nil || result.ToolCall.ToolName != "GetReview" || result.ToolCall.Arguments != `{"reviewID":"9007199254740993"}` {
			t.Fatalf("lost tool arguments: %+v", result)
		}
	}
}
