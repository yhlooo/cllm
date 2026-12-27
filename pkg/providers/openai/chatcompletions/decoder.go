package chatcompletions

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/openai/openai-go"

	"github.com/yhlooo/cllm/pkg/providers"
)

// ChatCompletionResponseDecoder 对话补全响应解码器
type ChatCompletionResponseDecoder struct {
	Reader                io.Reader
	ReasoningContentField string
}

var _ providers.Decoder = (*ChatCompletionResponseDecoder)(nil)

// Next 解析获取下一个消息
func (d ChatCompletionResponseDecoder) Next() (providers.Message, error) {
	content, err := io.ReadAll(d.Reader)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, io.EOF
	}

	data := openai.ChatCompletion{}
	if err := json.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("decode response from json error: %w, content: %s", err, string(content))
	}

	return &ChatCompletionResponse{
		RawOnlyMessage: providers.RawOnlyMessage{
			RawData: content,
		},
		ChatCompletion:        data,
		ReasoningContentField: d.ReasoningContentField,
	}, nil
}

// NewChatCompletionChunkDecoder 创建 ChatCompletionChunkDecoder
func NewChatCompletionChunkDecoder(r io.Reader, reasoningContentField string) ChatCompletionChunkDecoder {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 100<<20)
	return ChatCompletionChunkDecoder{
		scanner:               scanner,
		reasoningContentField: reasoningContentField,
	}
}

// ChatCompletionChunkDecoder 对话补全流式输出块解码器
type ChatCompletionChunkDecoder struct {
	scanner               *bufio.Scanner
	reasoningContentField string
}

var _ providers.Decoder = ChatCompletionChunkDecoder{}

// Next 解析获取下一个消息
func (d ChatCompletionChunkDecoder) Next() (providers.Message, error) {
	for d.scanner.Scan() {
		content := d.scanner.Text()
		if strings.HasPrefix(content, "data:") {
			content = content[5:]
		}
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}
		if content == "[DONE]" {
			break
		}

		data := openai.ChatCompletionChunk{}
		if err := json.Unmarshal([]byte(content), &data); err != nil {
			return nil, fmt.Errorf("decode chunk from json error: %w, content: %s", err, content)
		}

		return &ChatCompletionChunk{
			RawOnlyMessage: providers.RawOnlyMessage{
				RawData: []byte(content + "\n"),
			},
			ChatCompletionChunk:   data,
			ReasoningContentField: d.reasoningContentField,
		}, nil
	}

	if err := d.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}
