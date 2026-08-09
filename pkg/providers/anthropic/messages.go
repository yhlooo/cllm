package anthropic

import (
	"github.com/anthropics/anthropic-sdk-go"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// MessageResponse Anthropic Messages API 响应消息
type MessageResponse struct {
	providers.RawOnlyMessage
	anthropic.Message
}

var _ providers.Message = (*MessageResponse)(nil)

// MessageContent 返回对应的对话消息
func (msg *MessageResponse) MessageContent() []llm.MessageContentPart {
	return messageContentFromBlocks(msg.Content)
}

// MessageStreamEvent Anthropic Messages API 流式事件
type MessageStreamEvent struct {
	providers.RawOnlyMessage
	Event anthropic.MessageStreamEventUnion
}

var _ providers.Message = (*MessageStreamEvent)(nil)

// MessageContent 返回对应的对话消息
func (msg *MessageStreamEvent) MessageContent() []llm.MessageContentPart {
	var parts []llm.MessageContentPart

	switch msg.Event.Type {
	case "content_block_delta":
		switch msg.Event.Delta.Type {
		case "text_delta":
			if msg.Event.Delta.Text != "" {
				parts = append(parts, llm.TextPart(msg.Event.Delta.Text))
			}
		case "thinking_delta":
			if msg.Event.Delta.Thinking != "" {
				parts = append(parts, llm.ReasoningPart(msg.Event.Delta.Thinking))
			}
		}
	}

	return parts
}

// messageContentFromBlocks 从内容块提取消息内容
func messageContentFromBlocks(blocks []anthropic.ContentBlockUnion) []llm.MessageContentPart {
	var parts []llm.MessageContentPart
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if block.Text != "" {
				parts = append(parts, llm.TextPart(block.Text))
			}
		case "thinking":
			if block.Thinking != "" {
				parts = append(parts, llm.ReasoningPart(block.Thinking))
			}
		}
	}
	return parts
}
