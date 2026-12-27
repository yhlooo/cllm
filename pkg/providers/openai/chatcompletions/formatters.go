package chatcompletions

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/openai/openai-go"

	"github.com/yhlooo/cllm/pkg/providers"
)

// HumanReadableFormatter OpenAI 对话补全响应人类可读格式化器
type HumanReadableFormatter struct {
	Writer                io.Writer
	ShowReasoningContent  bool
	ReasoningContentField string

	reasoningContentStarted bool
}

var _ providers.Formatter = (*HumanReadableFormatter)(nil)

// Format 格式化响应并输出
func (f *HumanReadableFormatter) Format(msg providers.Message) error {
	switch typed := msg.(type) {
	case *ChatCompletionResponse:
		return f.formatResp(typed)
	case *ChatCompletionChunk:
		return f.formatChunk(typed)
	default:
		return fmt.Errorf("unsupported data type %T", msg)
	}
}

// formatResp 格式化响应并输出
func (f *HumanReadableFormatter) formatResp(resp *ChatCompletionResponse) error {
	if len(resp.Choices) == 0 {
		return nil
	}
	msg := resp.Choices[0].Message

	// 输出思考过程
	if f.ShowReasoningContent && f.ReasoningContentField != "" {
		content, ok := msg.JSON.ExtraFields[f.ReasoningContentField]
		if ok {
			var contentStr string
			if err := json.Unmarshal([]byte(content.Raw()), &contentStr); err != nil {
				return fmt.Errorf("invalid reasoning content: %w, content: %q (must be string)", err, content.Raw())
			}
			if contentStr != "" {
				_, err := f.Writer.Write([]byte("\x1b[2m" + strings.TrimSuffix(contentStr, "\n") + "\x1b[22m\n"))
				if err != nil {
					return err
				}
			}
		}
	}

	// 输出正文内容
	if _, err := f.Writer.Write([]byte(strings.TrimSuffix(msg.Content, "\n") + "\n")); err != nil {
		return err
	}

	// 输出拒绝原因
	if msg.Refusal != "" {
		content := "\x1b[33m" + strings.TrimSuffix(msg.Refusal, "\n") + "\x1b[39m\n"
		if _, err := f.Writer.Write([]byte(content)); err != nil {
			return err
		}
	}

	return nil
}

// formatChunk 格式化流式消息块并输出
func (f *HumanReadableFormatter) formatChunk(chunk *ChatCompletionChunk) error {
	if len(chunk.Choices) == 0 {
		return nil
	}
	choice := chunk.Choices[0]
	delta := choice.Delta

	// 输出思考过程
	if f.ShowReasoningContent && f.ReasoningContentField != "" {
		content, ok := delta.JSON.ExtraFields[f.ReasoningContentField]
		if ok {
			var contentStr string
			if err := json.Unmarshal([]byte(content.Raw()), &contentStr); err != nil {
				return fmt.Errorf("invalid reasoning content: %w, content: %q (must be string)", err, content.Raw())
			}
			if contentStr != "" {
				if !f.reasoningContentStarted {
					_, _ = f.Writer.Write([]byte("\x1b[2m"))
					f.reasoningContentStarted = true
				}
				_, err := f.Writer.Write([]byte(contentStr))
				if err != nil {
					return err
				}
			}
		}
	}

	if delta.Content == "" && delta.Refusal == "" && choice.FinishReason == "" {
		return nil
	}

	if f.reasoningContentStarted {
		_, _ = f.Writer.Write([]byte("\x1b[22m\n"))
		f.reasoningContentStarted = false
	}

	// 输出正文内容
	if _, err := f.Writer.Write([]byte(delta.Content)); err != nil {
		return err
	}

	// 输出拒绝原因
	if delta.Refusal != "" {
		if _, err := f.Writer.Write([]byte("\x1b[33m" + delta.Refusal + "\x1b[39m")); err != nil {
			return err
		}
	}

	// 输出结束原因
	if choice.FinishReason != "" {
		if _, err := f.Writer.Write([]byte("\n")); err != nil {
			return err
		}
		if choice.FinishReason != string(openai.CompletionChoiceFinishReasonStop) {
			if _, err := f.Writer.Write([]byte("[" + choice.FinishReason + "]\n")); err != nil {
				return err
			}
		}
	}
	return nil
}
