package biz

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/tmc/langchaingo/llms"
)

type schema map[string]any

func tool(name, description string, props schema, required ...string) llms.Tool {
	params := schema{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		params["required"] = required
	}
	return llms.Tool{Type: "function", Function: &llms.FunctionDefinition{
		Name: name, Description: description, Parameters: params,
	}}
}

func toolsForRole(role string) []llms.Tool {
	id := schema{"type": "string", "description": "仅使用用户给出的十进制 ID"}
	score := schema{"type": "integer", "minimum": 1, "maximum": 5}
	filters := schema{
		"keyword":  schema{"type": "string", "description": "评价正文中要匹配的短语，不含星级或状态"},
		"minScore": score, "maxScore": score,
		"sortBy":    schema{"type": "string", "enum": []string{"create_at", "score"}},
		"sortOrder": schema{"type": "string", "enum": []string{"asc", "desc"}},
		"page":      schema{"type": "integer", "minimum": 1},
		"size":      schema{"type": "integer", "minimum": 1, "maximum": 50},
	}
	tools := []llms.Tool{tool("GetReview", "根据评价 ID 获取单条评价和商家回复。", schema{"reviewID": id}, "reviewID")}
	if role != Merchant {
		filters["storeID"] = id
		filters["status"] = schema{"type": "integer", "enum": []int{10, 20, 30, 40}, "description": "10待审，20已发布，30已驳回，40已隐藏"}
		tools = append(tools, tool("ListReviewByStoreID", "按给定店铺 ID 获取最近评价。", schema{"storeID": id}, "storeID"))
	}
	if role == Customer {
		tools = append(tools, tool("ListMyReviews", "查看当前顾客最近发表的评价，包括未发布的评价。", schema{}))
	}
	return append(tools, tool("SearchReviews", "按关键词、星级、审核状态或排序检索。仅填写用户要求的筛选条件。商家自动限定本店，顾客默认查自己。", filters))
}

func (uc *AgentUsecase) retrieve(ctx context.Context, u *Claims, name, arguments string) ([]*Review, error) {
	if name == "ListMyReviews" {
		if u.Role != Customer {
			return nil, ErrForbidden
		}
		return uc.reviews.ListReviews(ctx, &ListReviewsParam{UserID: u.UserID})
	}
	// json.Number 同时接受十进制字符串和整数，避免雪花 ID 经过浮点数。
	var args struct {
		ReviewID, StoreID, UserID              json.Number
		Keyword, SortBy, SortOrder             string
		Status, MinScore, MaxScore, Page, Size int32
	}
	invalid := errors.BadRequest("INVALID_ARGUMENTS", "检索参数或 ID 无效")
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return nil, invalid
	}
	switch name {
	case "GetReview":
		id, err := args.ReviewID.Int64()
		if err != nil || id <= 0 {
			return nil, invalid
		}
		row, err := uc.reviews.GetReview(ctx, id)
		if err != nil {
			return nil, err
		}
		return []*Review{row}, nil
	case "ListReviewByStoreID", "SearchReviews":
		var p ListReviewsParam
		if name == "ListReviewByStoreID" || args.StoreID != "" {
			id, err := args.StoreID.Int64()
			if err != nil || id <= 0 {
				return nil, invalid
			}
			p.StoreID = id
		}
		if name == "SearchReviews" {
			if args.UserID != "" {
				id, err := args.UserID.Int64()
				if err != nil || id <= 0 {
					return nil, invalid
				}
				p.UserID = id
			}
			p.Keyword, p.Status = args.Keyword, args.Status
			p.MinScore, p.MaxScore = args.MinScore, args.MaxScore
			p.SortBy, p.SortOrder = args.SortBy, args.SortOrder
			p.Page, p.Size = args.Page, args.Size
			p.UseIndex = p.Keyword != ""
		}
		return uc.reviews.ListReviews(ctx, &p)
	default:
		return nil, errors.NotFound("TOOL_NOT_FOUND", "未知评价工具")
	}
}

// 不把用户 ID、订单号、附件或内部审核运营信息交给模型。
type reviewDocument struct {
	ReviewID     string `json:"reviewID"`
	Content      string `json:"content,omitempty"`
	Score        int32  `json:"score,omitempty"`
	ServiceScore int32  `json:"serviceScore,omitempty"`
	ExpressScore int32  `json:"expressScore,omitempty"`
	Status       string `json:"status"`
	Reply        string `json:"reply,omitempty"`
}

func document(r *Review) reviewDocument {
	status := map[int32]string{Pending: "待审核", Published: "已发布", Rejected: "已驳回", Hidden: "已隐藏"}
	doc := reviewDocument{ReviewID: strconv.FormatInt(r.ReviewID, 10), Status: status[r.Status]}
	if r.Status != Rejected {
		doc.Content, doc.Reply = r.Content, r.Reply
		doc.Score, doc.ServiceScore, doc.ExpressScore = r.Score, r.ServiceScore, r.ExpressScore
	}
	return doc
}
