package chatcompletions

import (
	"encoding/json"

	"github.com/openai/openai-go"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// ChatCompletionResponse 对话补全响应
type ChatCompletionResponse struct {
	providers.RawOnlyMessage
	openai.ChatCompletion
	ReasoningContentField string
}

var _ providers.Message = (*ChatCompletionResponse)(nil)

// MessageContent 返回对应的对话消息
func (msg *ChatCompletionResponse) MessageContent() []llm.MessageContentPart {
	if len(msg.Choices) == 0 {
		return nil
	}

	oaiMsg := msg.Choices[0].Message
	var parts []llm.MessageContentPart

	if msg.ReasoningContentField != "" {
		content, ok := msg.JSON.ExtraFields[msg.ReasoningContentField]
		if ok {
			var contentStr string
			_ = json.Unmarshal([]byte(content.Raw()), &contentStr)
			if contentStr != "" {
				parts = append(parts, llm.ReasoningPart(contentStr))
			}
		}
	}
	if oaiMsg.Content != "" {
		parts = append(parts, llm.TextPart(oaiMsg.Content))
	}
	for _, call := range oaiMsg.ToolCalls {
		parts = append(parts, llm.ToolCallPart(call.ID, call.Function.Name, call.Function.Arguments))
	}
	if oaiMsg.Refusal != "" {
		parts = append(parts, llm.RefusalPart(oaiMsg.Refusal))
	}

	return parts
}

// ChatCompletionChunk 对话补全流式输出块
type ChatCompletionChunk struct {
	providers.RawOnlyMessage
	openai.ChatCompletionChunk
	ReasoningContentField string
}

var _ providers.Message = (*ChatCompletionChunk)(nil)

// MessageContent 返回对应的对话消息
func (msg *ChatCompletionChunk) MessageContent() []llm.MessageContentPart {
	if len(msg.Choices) == 0 {
		return nil
	}

	delta := msg.Choices[0].Delta
	var parts []llm.MessageContentPart

	if msg.ReasoningContentField != "" {
		content, ok := delta.JSON.ExtraFields[msg.ReasoningContentField]
		if ok {
			var contentStr string
			_ = json.Unmarshal([]byte(content.Raw()), &contentStr)
			if contentStr != "" {
				parts = append(parts, llm.ReasoningPart(contentStr))
			}
		}
	}
	if delta.Content != "" {
		parts = append(parts, llm.TextPart(delta.Content))
	}
	for _, call := range delta.ToolCalls {
		parts = append(parts, llm.ToolCallPart(call.ID, call.Function.Name, call.Function.Arguments))
	}
	if delta.Refusal != "" {
		parts = append(parts, llm.RefusalPart(delta.Refusal))
	}

	return parts
}
