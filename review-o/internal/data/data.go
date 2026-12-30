package data

import (
	"github.com/google/wire"
	"github.com/lalallahua/ecommerce-review/internal/reviewclient"
	"github.com/lalallahua/ecommerce-review/review-o/internal/conf"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
)

var ProviderSet = wire.NewSet(NewData, NewOperationRepo)

type Data struct{ rc v1.ReviewClient }

func NewData(c *conf.Registry) (*Data, func(), error) {
	rc, close, err := reviewclient.Connect(c.GetConsul().GetAddress(), c.GetConsul().GetScheme())
	if err != nil {
		return nil, nil, err
	}
	return &Data{rc}, close, nil
}
