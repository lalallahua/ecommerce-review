package server

import (
	"github.com/lalallahua/ecommerce-review/review-service/internal/conf"

	"github.com/go-kratos/kratos/contrib/registry/consul/v3"
	"github.com/go-kratos/kratos/v3/registry"
	"github.com/google/wire"
	"github.com/hashicorp/consul/api"
)

// ProviderSet is server providers. 把新注册的内容传进去
var ProviderSet = wire.NewSet(NewGRPCServer, NewHTTPServer, NewRegistrar)

func NewRegistrar(conf *conf.Registry) (registry.Registrar, error) {
	if conf.GetConsul().GetAddress() == "" {
		return nil, nil
	}
	c := api.DefaultConfig()
	c.Address = conf.Consul.Address // 使用配置文件中的值
	c.Scheme = conf.Consul.Scheme
	client, err := api.NewClient(c)
	if err != nil {
		return nil, err
	}
	reg := consul.New(client, consul.WithHealthCheck(true))
	return reg, nil
}
