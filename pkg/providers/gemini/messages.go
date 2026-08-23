package gemini

import (
	"encoding/json"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// GenerateContentResponse 对话内容生成响应
type GenerateContentResponse struct {
	providers.RawOnlyMessage
	genai.GenerateContentResponse
}

var _ providers.Message = (*GenerateContentResponse)(nil)

// MessageContent 返回对应的对话消息
func (msg *GenerateContentResponse) MessageContent() []llm.MessageContentPart {
	return messageContentFromResponse(msg.GenerateContentResponse, false)
}

// GenerateContentChunk 对话内容生成流式输出块
type GenerateContentChunk struct {
	providers.RawOnlyMessage
	genai.GenerateContentResponse
}

var _ providers.Message = (*GenerateContentChunk)(nil)

// MessageContent 返回对应的对话消息
func (msg *GenerateContentChunk) MessageContent() []llm.MessageContentPart {
	return messageContentFromResponse(msg.GenerateContentResponse, true)
}

// messageContentFromResponse 从 GenerateContentResponse 提取消息内容
func messageContentFromResponse(resp genai.GenerateContentResponse, _ bool) []llm.MessageContentPart {
	if len(resp.Candidates) == 0 {
		return nil
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil {
		return nil
	}

	var parts []llm.MessageContentPart
	for _, part := range candidate.Content.Parts {
		if part.FunctionCall != nil {
			// 工具调用：参数序列化回 JSON 字符串
			argsRaw, err := json.Marshal(part.FunctionCall.Args)
			if err != nil || string(argsRaw) == "null" {
				argsRaw = []byte("{}")
			}
			parts = append(parts, llm.ToolCallPart(
				part.FunctionCall.ID,
				part.FunctionCall.Name,
				string(argsRaw),
			))
			continue
		}
		if part.Thought {
			if part.Text != "" {
				parts = append(parts, llm.ReasoningPart(part.Text))
			}
		} else if part.Text != "" {
			parts = append(parts, llm.TextPart(part.Text))
		}
	}

	return parts
}
