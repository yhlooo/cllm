package ollama

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"github.com/yhlooo/cllm/pkg/providers"
)

// ChatResponseDecoder Ollama Chat 响应解码器（非流式）
type ChatResponseDecoder struct {
	Reader io.Reader
}

var _ providers.Decoder = (*ChatResponseDecoder)(nil)

// Next 解析获取下一个消息
func (d *ChatResponseDecoder) Next() (providers.Message, error) {
	content, err := io.ReadAll(d.Reader)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, io.EOF
	}

	data := ChatResponse{}
	if err := json.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("decode response from json error: %w, content: %s", err, string(content))
	}

	return &ChatResponseMessage{
		RawOnlyMessage: providers.RawOnlyMessage{
			RawData: content,
		},
		ChatResponse: data,
	}, nil
}

// NewChatChunkDecoder 创建流式解码器
func NewChatChunkDecoder(r io.Reader) *ChatChunkDecoder {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 100<<20)
	return &ChatChunkDecoder{scanner: scanner}
}

// ChatChunkDecoder Ollama Chat 流式输出块解码器（NDJSON 格式）
type ChatChunkDecoder struct {
	scanner *bufio.Scanner
}

var _ providers.Decoder = (*ChatChunkDecoder)(nil)

// Next 解析获取下一个消息
func (d *ChatChunkDecoder) Next() (providers.Message, error) {
	for d.scanner.Scan() {
		line := d.scanner.Text()
		if line == "" {
			continue
		}

		data := ChatResponse{}
		if err := json.Unmarshal([]byte(line), &data); err != nil {
			return nil, fmt.Errorf("decode chunk from json error: %w, content: %s", err, line)
		}

		return &ChatResponseMessage{
			RawOnlyMessage: providers.RawOnlyMessage{
				RawData: []byte(line + "\n"),
			},
			ChatResponse: data,
		}, nil
	}

	if err := d.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}
