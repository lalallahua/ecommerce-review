package biz

import (
	"context"
	"github.com/go-kratos/kratos/contrib/middleware/jwt/v3"
	"github.com/go-kratos/kratos/v3/errors"
	jwtv5 "github.com/golang-jwt/jwt/v5"
)

const (
	Customer = "customer"
	Merchant = "merchant"
	Reviewer = "reviewer"
)

type Claims struct {
	jwtv5.RegisteredClaims
	UserID   int64  `json:"user_id,string"`
	StoreID  int64  `json:"store_id,string,omitempty"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

var ErrForbidden = errors.Forbidden("FORBIDDEN", "无权执行该操作")
var ErrCredentials = errors.Unauthorized("INVALID_CREDENTIALS", "用户名或密码错误")

func userFromContext(ctx context.Context) (*Claims, error) {
	c, _ := jwt.FromContext(ctx)
	u, ok := c.(*Claims)
	if !ok {
		return nil, errors.Unauthorized("UNAUTHORIZED", "请先登录")
	}
	return u, nil
}
func RequireRole(ctx context.Context, role string) (*Claims, error) {
	u, err := userFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if u.Role != role {
		return nil, ErrForbidden
	}
	return u, nil
}
