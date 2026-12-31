package service

import (
	"context"

	pb "github.com/lalallahua/ecommerce-review/review-service/api/ai/v1"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
)

// AgentService is the service for AI agent.
type AgentService struct {
	pb.UnimplementedAgentServiceServer

	uc *biz.AgentUsecase
}

// NewAgentService creates a new agent service.
func NewAgentService(uc *biz.AgentUsecase) *AgentService {
	return &AgentService{uc: uc}
}

// Process handles the user's natural language query.
func (s *AgentService) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
	result, err := s.uc.Process(ctx, req.SessionId, req.Query)
	if err != nil {
		return nil, err
	}
	out := &pb.ProcessResponse{FinalAnswer: result.FinalAnswer, ReviewIds: result.ReviewIDs}
	if c := result.ToolCall; c != nil {
		out.ToolCall = &pb.ToolCall{ToolName: c.ToolName, Arguments: c.Arguments}
	}
	return out, nil
}

// CallTool executes a specific tool.
func (s *AgentService) CallTool(ctx context.Context, req *pb.CallToolRequest) (*pb.CallToolResponse, error) {
	result, err := s.uc.CallTool(ctx, req.ToolName, req.Arguments, req.OriginalQuery)
	if err != nil {
		return nil, err
	}
	return &pb.CallToolResponse{Result: result}, nil
}
