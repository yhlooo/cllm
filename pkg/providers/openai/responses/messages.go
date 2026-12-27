package responses

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/responses"

	"github.com/yhlooo/cllm/pkg/llm"
)

// reasoningItemKey 原始推理项在会话消息元数据中的键
const reasoningItemKey = "openai.responses.reasoning"

// appendMessage 将一条会话消息转换为 Responses 请求中的 instructions 或 input 项。
// 一条助手消息可能包含多个推理项、文本和工具调用。
func (b *RequestBuilder) appendMessage(msg llm.Message) error {
	input := &b.params.Input.OfInputItemList

	switch msg.Role {
	case llm.RoleSystem, llm.RoleTool:
		var text strings.Builder
		for _, part := range msg.Content {
			if !part.IsText() {
				return fmt.Errorf("%s message requires text content", msg.Role)
			}
			text.WriteString(part.Text.Content)
		}

		if msg.Role == llm.RoleSystem {
			// 会话文件中可能有多轮系统提示，使用最近一次设置。
			b.params.Instructions = param.NewOpt(text.String())
		} else {
			// 工具结果通过 call_id 关联原始调用。
			*input = append(*input,
				responses.ResponseInputItemParamOfFunctionCallOutput(msg.ToolCallID, text.String()),
			)
		}

	case llm.RoleUser:
		var parts responses.ResponseInputMessageContentListParam
		for _, part := range msg.Content {
			switch {
			case part.IsText():
				parts = append(parts, responses.ResponseInputContentParamOfInputText(part.Text.Content))

			case part.IsBlob():
				blob := part.Blob
				data := "data:" + blob.MediaType + ";base64," + base64.StdEncoding.EncodeToString(blob.Content)

				switch {
				case strings.HasPrefix(blob.MediaType, "image/"):
					// 图片使用 input_image，其余文件使用带文件名的 input_file。
					image := responses.ResponseInputContentParamOfInputImage(
						responses.ResponseInputImageDetailAuto,
					)
					image.OfInputImage.ImageURL = param.NewOpt(data)
					parts = append(parts, image)

				case strings.HasPrefix(blob.MediaType, "audio/"):
					return fmt.Errorf("unsupported Responses audio attachment: %s", blob.Filename)

				default:
					parts = append(parts, responses.ResponseInputContentUnionParam{
						OfInputFile: &responses.ResponseInputFileParam{
							Filename: param.NewOpt(blob.Filename),
							FileData: param.NewOpt(data),
						},
					})
				}

			default:
				return fmt.Errorf("unsupported user message content")
			}
		}

		*input = append(*input,
			responses.ResponseInputItemParamOfMessage(parts, responses.EasyInputMessageRoleUser),
		)

	case llm.RoleAssistant:
		for _, part := range msg.Content {
			switch {
			case part.IsReasoning():
				// 仅回传 Responses 原始推理项，保留 ID 和加密内容。
				if raw := part.Reasoning.Meta[reasoningItemKey]; raw != "" {
					*input = append(*input,
						param.Override[responses.ResponseInputItemUnionParam](json.RawMessage(raw)),
					)
				}

			case part.IsText():
				if part.Text.Content != "" {
					*input = append(*input,
						responses.ResponseInputItemParamOfMessage(
							part.Text.Content,
							responses.EasyInputMessageRoleAssistant,
						),
					)
				}

			case part.IsRefusal():
				*input = append(*input,
					responses.ResponseInputItemParamOfMessage(
						part.Refusal.Content,
						responses.EasyInputMessageRoleAssistant,
					),
				)

			case part.IsToolCall():
				call := part.ToolCall
				*input = append(*input,
					responses.ResponseInputItemParamOfFunctionCall(call.Arguments, call.ID, call.Name),
				)

			default:
				return fmt.Errorf("unsupported assistant message content")
			}
		}

	default:
		return fmt.Errorf("unsupported role %q", msg.Role)
	}

	return nil
}

// outputParts 将完整输出项转换成会话消息，保留原始推理项以供下一轮回传。
func outputParts(items []responses.ResponseOutputItemUnion) []llm.MessageContentPart {
	var parts []llm.MessageContentPart
	for _, item := range items {
		switch item.Type {
		case "message":
			for _, content := range item.Content {
				switch content.Type {
				case "output_text":
					parts = append(parts, llm.TextPart(content.Text))
				case "refusal":
					parts = append(parts, llm.RefusalPart(content.Refusal))
				}
			}

		case "reasoning":
			var summary strings.Builder
			for _, part := range item.Summary {
				summary.WriteString(part.Text)
			}

			// 摘要可能为空，仍需保留原始推理项。
			reasoning := llm.ReasoningPart(summary.String())
			reasoning.Reasoning.Meta = map[string]string{
				reasoningItemKey: item.RawJSON(),
			}
			parts = append(parts, reasoning)

		case "function_call":
			parts = append(parts, llm.ToolCallPart(item.CallID, item.Name, item.Arguments))
		}
	}

	return parts
}
