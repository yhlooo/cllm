package gemini

import (
	"encoding/base64"
	"encoding/json"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	// metaKeyThoughtSignature 工具调用附加信息中 thoughtSignature 的键
	//
	// Gemini 3 模型要求回传 functionCall 时携带 thoughtSignature，
	// 签名是二进制数据，以 base64 编码存储在 Meta 中。
	metaKeyThoughtSignature = "thoughtSignature"
)

// decodeThoughtSignature 从工具调用附加信息中解码 thoughtSignature
func decodeThoughtSignature(meta map[string]string) []byte {
	if meta == nil {
		return nil
	}
	encoded, ok := meta[metaKeyThoughtSignature]
	if !ok {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return decoded
}

// GenerateContentResponse 对话内容生成响应
type GenerateContentResponse struct {
	providers.RawOnlyMessage
	genai.GenerateContentResponse
}

var (
	_ providers.Message          = (*GenerateContentResponse)(nil)
	_ providers.RetryableMessage = (*GenerateContentResponse)(nil)
)

// MessageContent 返回对应的对话消息
func (msg *GenerateContentResponse) MessageContent() []llm.MessageContentPart {
	return messageContentFromResponse(msg.GenerateContentResponse, false)
}

// RetryableReason 判断该消息是否可重试
func (msg *GenerateContentResponse) RetryableReason() (string, bool) {
	return retryableReason(msg.GenerateContentResponse)
}

// GenerateContentChunk 对话内容生成流式输出块
type GenerateContentChunk struct {
	providers.RawOnlyMessage
	genai.GenerateContentResponse
}

var (
	_ providers.Message          = (*GenerateContentChunk)(nil)
	_ providers.RetryableMessage = (*GenerateContentChunk)(nil)
)

// MessageContent 返回对应的对话消息
func (msg *GenerateContentChunk) MessageContent() []llm.MessageContentPart {
	return messageContentFromResponse(msg.GenerateContentResponse, true)
}

// RetryableReason 判断该消息是否可重试
func (msg *GenerateContentChunk) RetryableReason() (string, bool) {
	return retryableReason(msg.GenerateContentResponse)
}

// retryableReason 判断响应是否因模型侧异常而可重试
//
// MALFORMED_FUNCTION_CALL 是 Gemini 模型侧的已知间歇性问题：
// 模型决定调用函数但未输出有效的函数调用内容（多见于流式 + 思考模式），
// 重试请求可以显著降低该问题的影响。
func retryableReason(resp genai.GenerateContentResponse) (string, bool) {
	if len(resp.Candidates) == 0 {
		return "", false
	}
	reason := resp.Candidates[0].FinishReason
	if reason == genai.FinishReasonMalformedFunctionCall {
		return string(reason), true
	}
	return "", false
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
			callPart := llm.ToolCallPart(
				part.FunctionCall.ID,
				part.FunctionCall.Name,
				string(argsRaw),
			)
			// Gemini 3 模型要求回传 functionCall 时携带 thoughtSignature，
			// 以 base64 编码存入 Meta 原样保留
			if len(part.ThoughtSignature) > 0 {
				callPart.ToolCall.Meta = map[string]string{
					metaKeyThoughtSignature: base64.StdEncoding.EncodeToString(part.ThoughtSignature),
				}
			}
			parts = append(parts, callPart)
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
