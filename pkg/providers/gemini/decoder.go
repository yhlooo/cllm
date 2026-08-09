package gemini

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/providers"
)

// GenerateContentResponseDecoder 对话内容生成响应解码器（非流式）
type GenerateContentResponseDecoder struct {
	Reader io.Reader
}

var _ providers.Decoder = (*GenerateContentResponseDecoder)(nil)

// Next 解析获取下一个消息
func (d *GenerateContentResponseDecoder) Next() (providers.Message, error) {
	content, err := io.ReadAll(d.Reader)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, io.EOF
	}

	data := genai.GenerateContentResponse{}
	if err := json.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("decode response from json error: %w, content: %s", err, string(content))
	}

	return &GenerateContentResponse{
		RawOnlyMessage: providers.RawOnlyMessage{
			RawData: content,
		},
		GenerateContentResponse: data,
	}, nil
}

// NewGenerateContentChunkDecoder 创建流式解码器
func NewGenerateContentChunkDecoder(r io.Reader) *GenerateContentChunkDecoder {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 100<<20)
	return &GenerateContentChunkDecoder{scanner: scanner}
}

// GenerateContentChunkDecoder 对话内容生成流式输出块解码器
type GenerateContentChunkDecoder struct {
	scanner *bufio.Scanner
}

var _ providers.Decoder = (*GenerateContentChunkDecoder)(nil)

// Next 解析获取下一个消息
func (d *GenerateContentChunkDecoder) Next() (providers.Message, error) {
	for d.scanner.Scan() {
		line := d.scanner.Text()
		if strings.HasPrefix(line, "data:") {
			line = line[5:]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		data := genai.GenerateContentResponse{}
		if err := json.Unmarshal([]byte(line), &data); err != nil {
			return nil, fmt.Errorf("decode chunk from json error: %w, content: %s", err, line)
		}

		return &GenerateContentChunk{
			RawOnlyMessage: providers.RawOnlyMessage{
				RawData: []byte(line + "\n"),
			},
			GenerateContentResponse: data,
		}, nil
	}

	if err := d.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}
