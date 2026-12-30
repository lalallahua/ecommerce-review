package reviewclient

import (
	"context"
	"github.com/go-kratos/kratos/contrib/registry/consul/v3"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/hashicorp/consul/api"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
	"google.golang.org/grpc/metadata"
	"time"
)

func Connect(address, scheme string) (v1.ReviewClient, func(), error) {
	opts := []grpc.ClientOption{grpc.WithTimeout(4 * time.Second)}
	if address != "" {
		c := api.DefaultConfig()
		c.Address, c.Scheme = address, scheme
		client, err := api.NewClient(c)
		if err != nil {
			return nil, nil, err
		}
		opts = append(opts, grpc.WithDiscovery(consul.New(client)), grpc.WithEndpoint("discovery:///review.service"))
	} else {
		opts = append(opts, grpc.WithEndpoint("127.0.0.1:9492"))
	}
	conn, err := grpc.NewClient(context.Background(), opts...)
	if err != nil {
		return nil, nil, err
	}
	return v1.NewReviewClient(conn), func() { conn.Close() }, nil
}
func Forward(ctx context.Context) context.Context {
	tr, _ := transport.FromServerContext(ctx)
	return metadata.AppendToOutgoingContext(ctx, "authorization", tr.RequestHeader().Get("Authorization"))
}
