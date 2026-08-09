package providers

import (
	"github.com/yhlooo/cllm/pkg/llm"
)

// RawOnlyMessage 仅包含原始数据的消息
type RawOnlyMessage struct {
	RawData []byte
}

var _ Message = RawOnlyMessage{}

// MessageContent 返回对应的对话消息
func (msg RawOnlyMessage) MessageContent() []llm.MessageContentPart {
	return nil
}

// Raw 返回原始内容
func (msg RawOnlyMessage) Raw() []byte {
	if len(msg.RawData) == 0 {
		return nil
	}
	ret := make([]byte, len(msg.RawData))
	copy(ret, msg.RawData)
	return ret
}
