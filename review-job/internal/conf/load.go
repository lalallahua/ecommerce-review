package conf

import (
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
)

func Load(dir string) (*Bootstrap, error) {
	c := config.New(config.WithSource(file.NewSource(dir)))
	defer c.Close()
	if err := c.Load(); err != nil {
		return nil, err
	}
	var bc Bootstrap
	return &bc, c.Scan(&bc)
}
