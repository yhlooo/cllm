package anthropic

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/yhlooo/cllm/pkg/providers"
)

// MessageResponseDecoder Anthropic Messages API 响应解码器（非流式）
type MessageResponseDecoder struct {
	Reader io.Reader
}

var _ providers.Decoder = (*MessageResponseDecoder)(nil)

// Next 解析获取下一个消息
func (d *MessageResponseDecoder) Next() (providers.Message, error) {
	content, err := io.ReadAll(d.Reader)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, io.EOF
	}

	data := anthropic.Message{}
	if err := json.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("decode response from json error: %w, content: %s", err, string(content))
	}

	return &MessageResponse{
		RawOnlyMessage: providers.RawOnlyMessage{
			RawData: content,
		},
		Message: data,
	}, nil
}

// NewMessageStreamDecoder 创建流式 SSE 解码器
func NewMessageStreamDecoder(r io.Reader) *MessageStreamDecoder {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 100<<20)
	return &MessageStreamDecoder{scanner: scanner}
}

// MessageStreamDecoder Anthropic Messages API 流式 SSE 解码器
type MessageStreamDecoder struct {
	scanner *bufio.Scanner
}

var _ providers.Decoder = (*MessageStreamDecoder)(nil)

// Next 解析获取下一个消息（SSE 事件）
func (d *MessageStreamDecoder) Next() (providers.Message, error) {
	var (
		eventType string
		dataLine  string
	)

	for d.scanner.Scan() {
		line := d.scanner.Text()

		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(line[6:])
		} else if strings.HasPrefix(line, "data:") {
			dataLine = strings.TrimSpace(line[5:])
		} else if line == "" {
			// 空行表示 SSE 事件结束
			if dataLine == "" {
				continue
			}

			// 忽略 ping 事件
			if eventType == "ping" {
				eventType, dataLine = "", ""
				continue
			}

			// 忽略 message_start 和 message_stop（无内容输出）
			if eventType == "message_start" || eventType == "message_stop" {
				eventType, dataLine = "", ""
				continue
			}

			// 解析事件
			event := anthropic.MessageStreamEventUnion{}
			if err := json.Unmarshal([]byte(dataLine), &event); err != nil {
				return nil, fmt.Errorf("decode sse event from json error: %w, content: %s", err, dataLine)
			}

			// 重置状态
			eventType, dataLine = "", ""

			return &MessageStreamEvent{
				RawOnlyMessage: providers.RawOnlyMessage{
					RawData: []byte(dataLine + "\n"),
				},
				Event: event,
			}, nil
		}
	}

	if err := d.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}
