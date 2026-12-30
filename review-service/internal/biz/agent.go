package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/lalallahua/ecommerce-review/review-service/internal/client/ai"
	"strconv"
	"strings"
	"sync"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/tmc/langchaingo/llms"
)

// AgentUsecase is the usecase for AI agent.
type AgentUsecase struct {
	aiClient *ai.AIClient
	reviewUC *ReviewUsecase // Dependency on ReviewUsecase
	// simple in-memory memory store: sessionID -> messages
	memMu  sync.RWMutex
	memory map[string][]message
}

// NewAgentUsecase creates a new agent usecase.
func NewAgentUsecase(aiClient *ai.AIClient, reviewUC *ReviewUsecase) *AgentUsecase {
	return &AgentUsecase{
		aiClient: aiClient,
		reviewUC: reviewUC,
		memory:   make(map[string][]message),
	}
}

type AgentResult struct {
	FinalAnswer string
	ToolCall    *AgentCall
}
type AgentCall struct{ ToolName, Arguments string }

type message struct {
	Role string `json:"role"` // user | assistant
	Text string `json:"text"`
}

// Process handles the core logic of the agent by calling an LLM with conversation memory.
func (uc *AgentUsecase) Process(ctx context.Context, sessionID, query string) (*AgentResult, error) {
	user, err := userFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if uc.aiClient.GetLLM() == nil {
		return nil, errors.ServiceUnavailable("AI_DISABLED", "AI 助手未启用")
	}
	tools := getToolsForRole(user.Role)
	if sessionID != "" {
		sessionID = fmt.Sprintf("%d:%s", user.UserID, sessionID)
	}
	history := uc.getHistory(sessionID)
	prompt := buildSystemPromptWithMemory(tools, history, query)

	llmResponse, err := llms.GenerateFromSinglePrompt(
		ctx,
		uc.aiClient.GetLLM(),
		prompt,
	)
	if err != nil {

		return nil, errors.ServiceUnavailable("AI_FAILED", "模型暂时不可用")
	}

	// parse model output
	resp, err := parseLLMResponse(llmResponse)
	if err == nil {
		// persist memory
		uc.appendHistory(sessionID, message{Role: "user", Text: query})
		if resp.FinalAnswer != "" {
			uc.appendHistory(sessionID, message{Role: "assistant", Text: resp.FinalAnswer})
		}
	}
	return resp, err
}

// CallTool executes the tool with RBAC checks.
func (uc *AgentUsecase) CallTool(ctx context.Context, toolName, arguments, originalQuery string) (string, error) {
	user, err := userFromContext(ctx)
	if err != nil {
		return "", err
	}
	if uc.aiClient.GetLLM() == nil {
		return "", errors.ServiceUnavailable("AI_DISABLED", "AI 助手未启用")
	}
	var rawResult any

	switch toolName {
	case "GetReview":
		// Allowed for all logged-in users
		var args struct {
			ReviewID string `json:"reviewID"`
		}
		if err = json.Unmarshal([]byte(arguments), &args); err != nil {
			return "", errors.BadRequest("INVALID_ARGUMENTS", "无法解析GetReview的参数")
		}
		var reviewID int64
		reviewID, err = strconv.ParseInt(args.ReviewID, 10, 64)
		if err != nil {
			return "", errors.BadRequest("INVALID_ARGUMENTS", "reviewID必须是有效的数字")
		}
		rawResult, err = uc.reviewUC.GetReview(ctx, reviewID)

	case "ListReviewByStoreID":
		var args struct {
			StoreID string `json:"storeID"`
		}
		if err = json.Unmarshal([]byte(arguments), &args); err != nil {
			return "", errors.BadRequest("INVALID_ARGUMENTS", "无法解析ListReviewByStoreID的参数")
		}
		var storeID int64
		storeID, err = strconv.ParseInt(args.StoreID, 10, 64)
		if err != nil {
			return "", errors.BadRequest("INVALID_ARGUMENTS", "storeID必须是有效的数字")
		}

		rawResult, err = uc.reviewUC.ListReviews(ctx, &ListReviewsParam{StoreID: storeID})

	case "ListMyReviews":
		// Any logged-in role can view own reviews
		rawResult, err = uc.reviewUC.ListReviews(ctx, &ListReviewsParam{UserID: user.UserID})

	case "SearchReviews":
		var args struct {
			UserID   int64  `json:"userID"`
			StoreID  int64  `json:"storeID"`
			Status   int32  `json:"status"`
			MinScore int32  `json:"minScore"`
			MaxScore int32  `json:"maxScore"`
			Keyword  string `json:"keyword"`
			SortBy   string `json:"sortBy"`
			SortOrd  string `json:"sortOrder"`
			Page     int32  `json:"page"`
			Size     int32  `json:"size"`
		}
		if err = json.Unmarshal([]byte(arguments), &args); err != nil {
			return "", errors.BadRequest("INVALID_ARGUMENTS", "无法解析SearchReviews的参数")
		}
		param := &ListReviewsParam{
			UserID:    args.UserID,
			StoreID:   args.StoreID,
			Status:    args.Status,
			MinScore:  args.MinScore,
			MaxScore:  args.MaxScore,
			Keyword:   args.Keyword,
			SortBy:    args.SortBy,
			SortOrder: args.SortOrd,
			Page:      args.Page,
			Size:      args.Size,
		}
		rawResult, err = uc.reviewUC.ListReviews(ctx, param)

	default:
		return "", errors.NotFound("TOOL_NOT_FOUND", fmt.Sprintf("未找到名为 '%s' 的工具", toolName))
	}

	if err != nil {
		return "", err
	}

	return uc.summarizeResult(ctx, originalQuery, rawResult)
}

// summarizeResult sends the tool's output and original query to the LLM for a context-aware summary.
func (uc *AgentUsecase) summarizeResult(ctx context.Context, originalQuery string, result any) (string, error) {
	resultBytes, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("failed to marshal tool result: %w", err)
	}

	summaryPrompt := fmt.Sprintf(`
你是一个乐于助人的AI助手Cortex。一个工具已经运行完毕，并返回了以下的JSON数据。
你的任务是根据用户的“原始问题”，从这些JSON数据中提取用户最关心的信息，并组织成一段清晰、友好、易于理解的自然语言回复。
不要杜撰JSON中不存在的信息。直接呈现核心信息即可,优先使用分点作答的格式。

用户的原始问题: "%s"

工具返回的JSON数据:
%s

请根据用户的原始问题，生成你的自然语言回复。
`, originalQuery, string(resultBytes))

	summary, err := llms.GenerateFromSinglePrompt(ctx, uc.aiClient.GetLLM(), summaryPrompt)
	if err != nil {

		return string(resultBytes), nil
	}

	return summary, nil
}

// buildSystemPromptWithMemory builds a prompt that includes short conversation history.
func buildSystemPromptWithMemory(tools string, history []message, query string) string {
	var historyLines []string
	// keep last up to 6 turns (12 messages)
	start := 0
	if len(history) > 12 {
		start = len(history) - 12
	}
	for _, m := range history[start:] {
		prefix := "[用户]"
		if m.Role == "assistant" {
			prefix = "[Cortex]"
		}
		historyLines = append(historyLines, fmt.Sprintf("%s %s", prefix, m.Text))
	}
	joinedHistory := strings.Join(historyLines, "\n")
	if joinedHistory == "" {
		joinedHistory = "(无历史对话)"
	}
	return fmt.Sprintf(`
你是一个强大的人工智能助手，你的名字叫 Cortex。你的任务是帮助用户与评论系统进行交互。
你必须遵循以下规则：
1. 结合对话上下文回答问题；若需要数据请调用工具。
2. 如果你需要使用工具，从下面提供的可用工具列表中选择一个，并生成一个符合该工具参数格式的JSON对象。
3. 你的输出必须是一个单一的、可被解析的JSON对象，不得包含任何JSON以外的额外文本、解释或注释。
4. 如果用户的意图不明确或缺少必要信息，你应该直接回答，向用户提问以获取更多信息。
5. 如果用户的查询与评论系统无关，你应该直接回答。

对话历史：
%s

可用工具列表:
%s

用户的查询: "%s"

请严格按照以下格式输出JSON：
{

  "tool_call": { "tool_name": "...", "arguments": {} }
}
或者
{

  "final_answer": "你的直接回答内容。"
}

现在，请处理用户的查询。
`, joinedHistory, tools, query)
}

func (uc *AgentUsecase) getHistory(sessionID string) []message {
	if sessionID == "" {
		return nil
	}
	uc.memMu.RLock()
	defer uc.memMu.RUnlock()
	return append([]message(nil), uc.memory[sessionID]...)
}

func (uc *AgentUsecase) appendHistory(sessionID string, msg message) {
	if sessionID == "" {
		return
	}
	uc.memMu.Lock()
	defer uc.memMu.Unlock()
	uc.memory[sessionID] = append(uc.memory[sessionID], msg)
	// cap at 100 messages to prevent unbounded growth
	if len(uc.memory[sessionID]) > 100 {
		uc.memory[sessionID] = uc.memory[sessionID][len(uc.memory[sessionID])-100:]
	}
}

func getToolsForRole(role string) string {
	// Base tools available to any logged-in user with specific roles
	baseTools := []string{
		`{
			"name": "GetReview",
			"description": "根据评论ID获取单条评论的详细信息。",
			"parameters": { "type": "object", "properties": { "reviewID": { "type": "string", "description": "评论的唯一ID" } }, "required": ["reviewID"] }
		}`,
		`{
			"name": "ListReviewByStoreID",
			"description": "根据店铺ID查询该店铺的评论列表。商家只能查询自己店铺的评论。",
			"parameters": { "type": "object", "properties": { "storeID": { "type": "string", "description": "店铺的唯一ID" } }, "required": ["storeID"] }
		}`,
		`{
            "name": "SearchReviews",
            "description": "通用评论检索，支持评分范围、关键字与排序（create_at/score asc/desc）",
            "parameters": {
                "type": "object",
                "properties": {
                    "userID": {"type": "integer"},
                    "storeID": {"type": "integer"},
                    "status": {"type": "integer"},
                    "minScore": {"type": "integer"},
                    "maxScore": {"type": "integer"},
                    "keyword": {"type": "string"},
                    "sortBy": {"type": "string"},
                    "sortOrder": {"type": "string"},
                    "page": {"type": "integer"},
                    "size": {"type": "integer"}
                }
            }
        }`,
	}

	// Customer-specific tools
	customerTools := []string{
		`{
			"name": "ListMyReviews",
			"description": "查询我（当前登录用户）自己发布过的所有评论列表，不需要提供任何参数。",
			"parameters": { "type": "object", "properties": {} }
		}`,
	}

	var tools []string
	switch role {
	case "customer":
		tools = append(baseTools, customerTools...)
	case "merchant", "reviewer":
		tools = baseTools
	default:
		// For "public" or any other role, no tools are available.
		return "[]"
	}

	return fmt.Sprintf("[%s]", strings.Join(tools, ","))
}

type llmOutput struct {
	ToolCall *struct {
		ToolName  string          `json:"tool_name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"tool_call,omitempty"`
	FinalAnswer string `json:"final_answer,omitempty"`
}

func parseLLMResponse(response string) (*AgentResult, error) {
	sanitizedResponse := strings.Trim(response, " \n\r\t`")
	sanitizedResponse = strings.TrimPrefix(sanitizedResponse, "json")
	sanitizedResponse = strings.Trim(sanitizedResponse, " \n\r\t")

	var output llmOutput
	err := json.Unmarshal([]byte(sanitizedResponse), &output)
	if err != nil {
		return &AgentResult{FinalAnswer: response}, nil
	}

	resp := &AgentResult{FinalAnswer: output.FinalAnswer}

	if call := output.ToolCall; call != nil {
		// 模型可返回 JSON 对象或已序列化的参数，API 统一传递字符串。
		args := string(call.Arguments)
		if strings.HasPrefix(args, `"`) {
			if err := json.Unmarshal(call.Arguments, &args); err != nil {
				return nil, err
			}
		}
		resp.ToolCall = &AgentCall{ToolName: call.ToolName, Arguments: args}
	}

	return resp, nil
}
