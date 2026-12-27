package responses

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/openai/openai-go/packages/ssestream"
	"github.com/openai/openai-go/responses"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// message 一次解码得到的响应或 SSE 事件。
//
// 流式输出时，推理摘要可以立即显示，带有完整元数据的推理项要等到响应结束才能写入会话。
type message struct {
	providers.RawOnlyMessage

	parts   []llm.MessageContentPart // 写入会话的内容
	display []llm.MessageContentPart // 本次需要显示的内容
	final   bool                     // 是否为本轮最后一条消息
}

// MessageContent 返回用于构建助手消息的内容
func (m *message) MessageContent() []llm.MessageContentPart {
	return m.parts
}

// responseDecoder 非流式响应解码器
type responseDecoder struct {
	reader io.Reader
}

// Next 读取完整响应并转换为会话消息
func (d *responseDecoder) Next() (providers.Message, error) {
	raw, err := io.ReadAll(d.reader)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, io.EOF
	}

	var resp responses.Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode Responses JSON: %w", err)
	}
	if err := checkResponse(resp); err != nil {
		return nil, err
	}
	if resp.Output == nil {
		return nil, fmt.Errorf("missing Responses output")
	}

	parts := outputParts(resp.Output)
	return &message{
		RawOnlyMessage: providers.RawOnlyMessage{
			RawData: raw,
		},
		parts:   parts,
		display: parts,
		final:   true,
	}, nil
}

// checkResponse 检查 HTTP 请求成功后返回的模型执行状态
func checkResponse(resp responses.Response) error {
	if resp.Error.Message != "" {
		return fmt.Errorf("OpenAI Responses error: %s", resp.Error.Message)
	}

	switch resp.Status {
	case "", responses.ResponseStatusCompleted:
		return nil
	case responses.ResponseStatusIncomplete:
		return fmt.Errorf("incomplete OpenAI response: %s", resp.IncompleteDetails.Reason)
	default:
		return fmt.Errorf("unexpected OpenAI response status: %s", resp.Status)
	}
}

// streamDecoder Responses API 流式 SSE 解码器
type streamDecoder struct {
	events ssestream.Decoder

	// 并行工具调用的参数片段可能交错到达，按输出项 ID 分别累积。
	calls map[string]*pendingCall

	// 兼容完成事件省略 output 的服务，保留各个已完成的输出项。
	items []responses.ResponseOutputItemUnion

	// 记录已输出增量内容的项，避免在完成事件中重复显示。
	displayed map[string]bool

	completed bool
}

// pendingCall 保存工具调用的初始信息和增量参数
type pendingCall struct {
	item      responses.ResponseOutputItemUnion
	arguments strings.Builder
}

// newStreamDecoder 创建 SSE 解码器，响应体由驱动负责关闭
func newStreamDecoder(r io.Reader) *streamDecoder {
	return &streamDecoder{
		events:    ssestream.NewDecoder(&http.Response{Body: io.NopCloser(r)}),
		calls:     make(map[string]*pendingCall),
		displayed: make(map[string]bool),
	}
}

// Next 读取下一个 SSE 事件，直到收到完成事件
func (d *streamDecoder) Next() (providers.Message, error) {
	if d.completed {
		return nil, io.EOF
	}

	for d.events.Next() {
		event := d.events.Event()
		if len(bytes.TrimSpace(event.Data)) == 0 {
			continue
		}

		var data responses.ResponseStreamEventUnion
		if err := json.Unmarshal(event.Data, &data); err != nil {
			return nil, fmt.Errorf("decode Responses event: %w", err)
		}
		if data.Type == "" {
			data.Type = event.Type
		}

		msg := &message{
			RawOnlyMessage: providers.RawOnlyMessage{
				RawData: event.Data,
			},
		}

		switch data.Type {
		// 增量内容直接交给格式化器。
		case "response.output_text.delta":
			msg.display = []llm.MessageContentPart{llm.TextPart(data.Delta.OfString)}

		case "response.refusal.delta":
			msg.display = []llm.MessageContentPart{llm.RefusalPart(data.Delta.OfString)}

		case "response.reasoning_summary_text.delta":
			msg.display = []llm.MessageContentPart{llm.ReasoningPart(data.Delta.OfString)}

		// 一个工具调用从 output_item.added 开始，到 output_item.done 结束。
		case "response.output_item.added":
			if data.Item.Type == "function_call" {
				d.calls[data.Item.ID] = &pendingCall{item: data.Item}
			}

		case "response.function_call_arguments.delta":
			if call := d.calls[data.ItemID]; call != nil {
				call.arguments.WriteString(data.Delta.OfString)
			}

		case "response.function_call_arguments.done":
			if call := d.calls[data.ItemID]; call != nil {
				call.item.Arguments = data.Arguments
			}

		case "response.output_item.done":
			item := data.Item
			if call := d.calls[item.ID]; call != nil {
				if item.CallID == "" {
					item.CallID = call.item.CallID
				}
				if item.Name == "" {
					item.Name = call.item.Name
				}

				// 优先使用最终参数，缺失时依次回退到 arguments.done 和拼接的增量。
				if item.Arguments == "" {
					item.Arguments = call.item.Arguments
					if item.Arguments == "" {
						item.Arguments = call.arguments.String()
					}
				}

				delete(d.calls, item.ID)
			}
			d.items = append(d.items, item)

		case "response.completed":
			if err := checkResponse(data.Response); err != nil {
				return nil, err
			}

			items := data.Response.Output
			if items == nil {
				items = d.items
			}

			// 文本和拒绝信息已按增量写入会话。推理项和工具调用只在完成后写入。
			for _, item := range items {
				parts := outputParts([]responses.ResponseOutputItemUnion{item})
				if d.displayed[item.ID] {
					if item.Type == "message" {
						continue
					}
				} else {
					msg.display = append(msg.display, parts...)
				}

				msg.parts = append(msg.parts, parts...)
			}

			msg.final = true
			d.completed = true

		case "response.failed", "response.incomplete":
			if err := checkResponse(data.Response); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("OpenAI Responses event: %s", data.Type)

		case "error":
			return nil, fmt.Errorf("OpenAI Responses error: %s", data.Message)

		case "":
			return nil, fmt.Errorf("missing Responses event type")
		}

		if !msg.final && len(msg.display) > 0 {
			d.displayed[data.ItemID] = true
			if data.Type != "response.reasoning_summary_text.delta" {
				msg.parts = msg.display
			}
		}

		return msg, nil
	}

	if err := d.events.Err(); err != nil {
		return nil, err
	}

	// 连接提前断开时，不能把部分输出当作已完成的回复。
	return nil, io.ErrUnexpectedEOF
}
