package snowflake

import (
	"errors"
	"time"

	sf "github.com/bwmarrin/snowflake"
)

// 雪花算法生成
// 本质上只是为了获取一个全局唯一ID

var (
	InvalidInitParamErr  = errors.New("snowflake初始化失败，无效的startTime或machineID")
	InvalidTimeFormatErr = errors.New("snowflake初始化失败，无效的startTime格式")
)

var node *sf.Node

// Init雪花算法初始化配置
func Init(startTime string, machineID int64) error {
	if machineID <= 0 || len(startTime) == 0 {
		return InvalidInitParamErr
	}
	var st time.Time
	st, err := time.Parse("2006-01-02", startTime)
	if err != nil {
		return InvalidTimeFormatErr
	}
	sf.Epoch = st.UnixNano() / 1000000
	node, err = sf.NewNode(machineID)
	return err
}

// GenID 生成一个ID
func GenID() int64 {
	return node.Generate().Int64()
}
