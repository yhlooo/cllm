package gemini

import (
	"fmt"
	"io"
	"strings"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/providers"
)

// HumanReadableFormatter Gemini 对话内容生成响应人类可读格式化器
type HumanReadableFormatter struct {
	Writer               io.Writer
	ShowReasoningContent bool
}

var _ providers.Formatter = (*HumanReadableFormatter)(nil)

// Format 格式化响应并输出
func (f *HumanReadableFormatter) Format(msg providers.Message) error {
	switch typed := msg.(type) {
	case *GenerateContentResponse:
		return f.formatResp(typed.GenerateContentResponse)
	case *GenerateContentChunk:
		return f.formatChunk(typed.GenerateContentResponse)
	default:
		return fmt.Errorf("unsupported data type %T", msg)
	}
}

// formatResp 格式化非流式响应并输出
func (f *HumanReadableFormatter) formatResp(resp genai.GenerateContentResponse) error {
	if len(resp.Candidates) == 0 {
		return nil
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil {
		return nil
	}

	for _, part := range candidate.Content.Parts {
		if part.Thought {
			if f.ShowReasoningContent && part.Text != "" {
				if _, err := f.Writer.Write([]byte(
					"\x1b[2m" + strings.TrimSuffix(part.Text, "\n") + "\x1b[22m\n",
				)); err != nil {
					return err
				}
			}
		} else if part.Text != "" {
			if _, err := f.Writer.Write([]byte(
				strings.TrimSuffix(part.Text, "\n") + "\n",
			)); err != nil {
				return err
			}
		}
	}

	// 输出结束原因
	if candidate.FinishReason != "" &&
		candidate.FinishReason != genai.FinishReasonStop {
		if _, err := f.Writer.Write([]byte(
			"[" + string(candidate.FinishReason) + "]\n",
		)); err != nil {
			return err
		}
	}

	return nil
}

// formatChunk 格式化流式消息块并输出
func (f *HumanReadableFormatter) formatChunk(chunk genai.GenerateContentResponse) error {
	if len(chunk.Candidates) == 0 {
		return nil
	}

	candidate := chunk.Candidates[0]
	if candidate.Content == nil {
		return nil
	}

	for _, part := range candidate.Content.Parts {
		if part.Thought {
			if f.ShowReasoningContent && part.Text != "" {
				if _, err := f.Writer.Write([]byte(
					"\x1b[2m" + part.Text + "\x1b[22m",
				)); err != nil {
					return err
				}
			}
		} else if part.Text != "" {
			if _, err := f.Writer.Write([]byte(part.Text)); err != nil {
				return err
			}
		}
	}

	if candidate.FinishReason != "" {
		if _, err := f.Writer.Write([]byte("\n")); err != nil {
			return err
		}
		if candidate.FinishReason != genai.FinishReasonStop {
			if _, err := f.Writer.Write([]byte(
				"[" + string(candidate.FinishReason) + "]\n",
			)); err != nil {
				return err
			}
		}
	}

	return nil
}
