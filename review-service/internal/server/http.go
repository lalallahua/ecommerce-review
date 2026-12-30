package server

import (
	_ "github.com/lalallahua/ecommerce-review/internal/httpjson"
	ai_v1 "github.com/lalallahua/ecommerce-review/review-service/api/ai/v1"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
	user_v1 "github.com/lalallahua/ecommerce-review/review-service/api/user/v1"
	"github.com/lalallahua/ecommerce-review/review-service/frontend"
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"
	"github.com/lalallahua/ecommerce-review/review-service/internal/service"
	"net/http"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

func NewHTTPServer(c *conf.Server, review *service.ReviewService, agent *service.AgentService, user *service.UserService, key []byte) *kratoshttp.Server {

	opts := []kratoshttp.ServerOption{kratoshttp.Middleware(recovery.Recovery(), auth(key), validate.Validator())}
	if c.Http.Network != "" {
		opts = append(opts, kratoshttp.Network(c.Http.Network))
	}
	if c.Http.Addr != "" {
		opts = append(opts, kratoshttp.Address(c.Http.Addr))
	}
	if c.Http.Timeout != nil {
		opts = append(opts, kratoshttp.Timeout(c.Http.Timeout.AsDuration()))
	}

	srv := kratoshttp.NewServer(opts...)
	v1.RegisterReviewHTTPServer(srv, review)
	ai_v1.RegisterAgentServiceHTTPServer(srv, agent)
	user_v1.RegisterUserHTTPServer(srv, user)

	files := http.FileServer(http.FS(frontend.Files))
	srv.Handle("/", files)
	for _, path := range []string{"/user/", "/dashboard/", "/agent/", "/ai-agent/"} {
		srv.Handle(path, http.RedirectHandler("/", http.StatusFound))
	}
	return srv
}
