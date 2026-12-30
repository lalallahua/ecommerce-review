package server

import (
	"context"
	"github.com/go-kratos/kratos/contrib/middleware/jwt/v3"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	jwtv5 "github.com/golang-jwt/jwt/v5"
	user "github.com/lalallahua/ecommerce-review/review-service/api/user/v1"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
)

func auth(key []byte) middleware.Middleware {
	verify := jwt.Server(func(*jwtv5.Token) (any, error) { return key, nil },
		jwt.WithClaims(func() jwtv5.Claims { return &biz.Claims{} }), jwt.WithParserOptions(jwtv5.WithExpirationRequired()))
	return func(next middleware.Handler) middleware.Handler {
		protected := verify(next)
		return func(ctx context.Context, req any) (any, error) {
			tr, _ := transport.FromServerContext(ctx)
			switch tr.Operation() {
			case user.OperationUserLogin, user.OperationUserRegister:
				return next(ctx, req)
			default:
				return protected(ctx, req)
			}
		}
	}
}
