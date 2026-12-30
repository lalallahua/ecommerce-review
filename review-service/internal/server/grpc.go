package server

import (
	ai_v1 "github.com/lalallahua/ecommerce-review/review-service/api/ai/v1"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
	user_v1 "github.com/lalallahua/ecommerce-review/review-service/api/user/v1"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-service/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer new a gRPC server.
func NewGRPCServer(c *conf.Server, review *service.ReviewService, agent *service.AgentService, user *service.UserService, key []byte) *grpc.Server {
	var opts = []grpc.ServerOption{
		grpc.Middleware(
			recovery.Recovery(),
			auth(key), validate.Validator(),
		),
	}
	if c.Grpc.Network != "" {
		opts = append(opts, grpc.Network(c.Grpc.Network))
	}
	if c.Grpc.Addr != "" {
		opts = append(opts, grpc.Address(c.Grpc.Addr))
	}
	if c.Grpc.Timeout != nil {
		opts = append(opts, grpc.Timeout(c.Grpc.Timeout.AsDuration()))
	}
	srv := grpc.NewServer(opts...)
	v1.RegisterReviewServer(srv, review)
	ai_v1.RegisterAgentServiceServer(srv, agent)
	user_v1.RegisterUserServer(srv, user)
	return srv
}
