// Package httpjson uses protobuf JSON for API messages so 64-bit IDs survive browser round trips.
package httpjson

import (
	"encoding/json"

	"github.com/go-kratos/kratos/v3/encoding"
	_ "github.com/go-kratos/kratos/v3/encoding/json"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type codec struct{}

func (codec) Name() string { return "json" }
func (codec) Marshal(v any) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(msg)
	}
	return json.Marshal(v)
}
func (codec) Unmarshal(b []byte, v any) error {
	if msg, ok := v.(proto.Message); ok {
		return protojson.Unmarshal(b, msg)
	}
	return json.Unmarshal(b, v)
}
func init() { encoding.RegisterCodec(codec{}) }
