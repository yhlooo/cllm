package ollama

import (
	"encoding/json"
	"fmt"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// ChatResponseMessage Ollama Chat 响应消息
type ChatResponseMessage struct {
	providers.RawOnlyMessage
	ChatResponse
}

var _ providers.Message = (*ChatResponseMessage)(nil)

// MessageContent 返回对应的对话消息
func (msg *ChatResponseMessage) MessageContent() []llm.MessageContentPart {
	var parts []llm.MessageContentPart

	if msg.Message.Thinking != "" {
		parts = append(parts, llm.ReasoningPart(msg.Message.Thinking))
	}
	if msg.Message.Content != "" {
		parts = append(parts, llm.TextPart(msg.Message.Content))
	}
	for _, call := range msg.Message.ToolCalls {
		// 旧版本服务可能不回填 id，以序号合成（同一响应内序号唯一且跨分片稳定）
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("call-%d", call.Function.Index)
		}

		// 参数序列化回 JSON 字符串
		argsRaw, err := json.Marshal(call.Function.Arguments)
		if err != nil || string(argsRaw) == "null" {
			argsRaw = []byte("{}")
		}

		parts = append(parts, llm.ToolCallPart(
			id,
			call.Function.Name,
			string(argsRaw),
		))
	}

	return parts
}
