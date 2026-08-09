package ollama

import (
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

	return parts
}
