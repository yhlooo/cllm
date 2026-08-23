package anthropic

import (
	"encoding/json"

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
	case "content_block_start":
		// 工具调用块开始时输出工具调用（ID 与名称）
		if msg.Event.ContentBlock.Type == "tool_use" {
			parts = append(parts, llm.ToolCallPart(
				msg.Event.ContentBlock.ID,
				msg.Event.ContentBlock.Name,
				toolUseInputFromAny(msg.Event.ContentBlock.Input),
			))
		}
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
		case "input_json_delta":
			// 工具调用参数以 JSON 分片形式增量输出，与前面的工具调用合并
			if msg.Event.Delta.PartialJSON != "" {
				parts = append(parts, llm.ToolCallPart("", "", msg.Event.Delta.PartialJSON))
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
		case "tool_use":
			parts = append(parts, llm.ToolCallPart(
				block.ID,
				block.Name,
				toolUseInput(block.Input),
			))
		}
	}
	return parts
}

// toolUseInput 将 tool_use 块的输入 JSON 归一化为工具调用参数
//
// 流式模式下启用细粒度工具流式输出时，content_block_start 事件的输入为 "{}"，
// 实际参数通过后续 input_json_delta 事件增量输出，此时返回空字符串以等待合并。
func toolUseInput(input json.RawMessage) string {
	content := string(input)
	if content == "{}" || content == "" || content == "null" {
		return ""
	}
	return content
}

// toolUseInputFromAny 将 content_block_start 事件中的任意类型输入归一化为工具调用参数
func toolUseInputFromAny(input any) string {
	switch typed := input.(type) {
	case json.RawMessage:
		return toolUseInput(typed)
	case string:
		if typed == "{}" || typed == "" || typed == "null" {
			return ""
		}
		return typed
	case nil:
		return ""
	default:
		raw, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return toolUseInput(raw)
	}
}
