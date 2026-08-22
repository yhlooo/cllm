package ollama

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	ollamaChatURI = "/api/chat"
)

// NewRequestBuilder 创建 Ollama Chat 请求构造器
func NewRequestBuilder() *RequestBuilder {
	return &RequestBuilder{}
}

// RequestBuilder Ollama Chat 请求构造器
type RequestBuilder struct {
	ctx         context.Context
	url         string
	apiKey      string
	extraHeader http.Header

	params ChatRequest
	stream bool

	errors []error
}

var _ providers.RequestBuilder = (*RequestBuilder)(nil)

// WithContext 带上上下文
func (b RequestBuilder) WithContext(ctx context.Context) providers.RequestBuilder {
	b.ctx = ctx
	return b
}

// WithURL 带上 URL
func (b RequestBuilder) WithURL(url string) providers.RequestBuilder {
	if url == "" {
		return b
	}
	b.url = url
	return b
}

// WithBaseURL 带上 URL 前缀，自动拼接 /api/chat
func (b RequestBuilder) WithBaseURL(baseURL string) providers.RequestBuilder {
	if baseURL == "" {
		return b
	}
	b.url = strings.TrimSuffix(baseURL, "/") + ollamaChatURI
	return b
}

// WithAPIKey 带上认证 API Key
func (b RequestBuilder) WithAPIKey(apiKey string) providers.RequestBuilder {
	b.apiKey = apiKey
	return b
}

// WithHeader 带上请求头
func (b RequestBuilder) WithHeader(key, value string) providers.RequestBuilder {
	if b.extraHeader == nil {
		b.extraHeader = http.Header{}
	}
	b.extraHeader.Add(key, value)
	return b
}

// WithModel 带上模型名
func (b RequestBuilder) WithModel(model string) providers.RequestBuilder {
	b.params.Model = model
	return b
}

// WithTools 带上可用工具
func (b RequestBuilder) WithTools(tools []llm.ToolDesc) providers.RequestBuilder {
	for _, tool := range tools {
		b.params.Tools = append(b.params.Tools, Tool{
			Type: "function",
			Function: ToolFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.InputSchema,
			},
		})
	}
	return b
}

// WithStream 带上指定流式模式开关
func (b RequestBuilder) WithStream(enabled bool) providers.RequestBuilder {
	b.stream = enabled
	return b
}

// WithOptions 带上指定请求选项
func (b RequestBuilder) WithOptions(opts providers.RequestOptions) providers.RequestBuilder {
	oOpts, ok := opts.(*RequestOptions)
	if !ok {
		b.errors = append(b.errors, fmt.Errorf(
			"unknown options type: %T, expected be: %T",
			opts, &RequestOptions{},
		))
		return b
	}

	if oOpts.Format != "" {
		b.params.Format = oOpts.Format
	}
	if oOpts.KeepAlive != "" {
		b.params.KeepAlive = oOpts.KeepAlive
	}
	if oOpts.Think != "" {
		b.params.Think = parseThink(oOpts.Think)
	}
	if oOpts.Logprobs {
		b.params.Logprobs = true
	}
	if oOpts.TopLogprobs != 0 {
		b.params.TopLogprobs = oOpts.TopLogprobs
	}

	// 组装 Options 子结构
	var ollamaOpts Options
	hasOptions := false
	if oOpts.Temperature != 0 {
		ollamaOpts.Temperature = Float64Ptr(oOpts.Temperature)
		hasOptions = true
	}
	if oOpts.TopP != 0 {
		ollamaOpts.TopP = Float64Ptr(oOpts.TopP)
		hasOptions = true
	}
	if oOpts.TopK != 0 {
		tk := int(oOpts.TopK)
		ollamaOpts.TopK = &tk
		hasOptions = true
	}
	if oOpts.NumPredict != 0 {
		np := int(oOpts.NumPredict)
		ollamaOpts.NumPredict = &np
		hasOptions = true
	}
	if len(oOpts.Stop) > 0 {
		ollamaOpts.Stop = oOpts.Stop
		hasOptions = true
	}
	if oOpts.Seed != 0 {
		s := int(oOpts.Seed)
		ollamaOpts.Seed = &s
		hasOptions = true
	}
	if hasOptions {
		b.params.Options = &ollamaOpts
	}

	return b
}

// WithMessages 带上消息
func (b RequestBuilder) WithMessages(messages ...llm.Message) providers.RequestBuilder {
	for _, msg := range messages {
		ollamaMsg, err := newOllamaMessage(msg)
		if err != nil {
			b.errors = append(b.errors, err)
			continue
		}
		b.params.Messages = append(b.params.Messages, ollamaMsg)
	}
	return b
}

// BuildBody 构建请求体内容
func (b RequestBuilder) BuildBody() (any, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}
	params := b.params
	params.Stream = b.stream
	return params, nil
}

// Build 构建请求
func (b RequestBuilder) Build() (*http.Request, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}

	params, err := b.BuildBody()
	if err != nil {
		return nil, err
	}

	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode params to json error: %w", err)
	}

	if b.ctx == nil {
		b.ctx = context.Background()
	}
	body := bytes.NewReader(paramsRaw)

	req, err := http.NewRequestWithContext(b.ctx, http.MethodPost, b.url, body)
	if err != nil {
		return req, err
	}

	req.Header.Set("Content-Type", "application/json")

	if b.apiKey != "" {
		req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", b.apiKey))
	}
	maps.Copy(req.Header, b.extraHeader)

	return req, nil
}

// newOllamaMessage 将 llm.Message 转换为 ChatMessage
func newOllamaMessage(msg llm.Message) (ChatMessage, error) {
	switch msg.Role {
	case llm.RoleSystem:
		return ChatMessage{
			Role:    "system",
			Content: joinTextContent(msg.Content),
		}, nil

	case llm.RoleUser:
		content := joinTextContent(msg.Content)
		// 提取图片
		var images []string
		for _, part := range msg.Content {
			if part.IsBlob() {
				blob := part.Blob
				if strings.HasPrefix(blob.MediaType, "image/") {
					images = append(images, base64.StdEncoding.EncodeToString(blob.Content))
				} else {
					return ChatMessage{},
						fmt.Errorf("unsupported blob media type: %q (only image/* is supported)", blob.MediaType)
				}
			}
		}
		return ChatMessage{
			Role:    "user",
			Content: content,
			Images:  images,
		}, nil

	case llm.RoleAssistant:
		var texts []string
		var thinking []string
		for _, part := range msg.Content {
			if part.IsText() {
				texts = append(texts, part.Text.Content)
			} else if part.IsReasoning() {
				thinking = append(thinking, part.Reasoning.Content)
			} else if part.IsRefusal() {
				texts = append(texts, part.Refusal.Content)
			}
		}
		return ChatMessage{
			Role:     "assistant",
			Content:  strings.Join(texts, ""),
			Thinking: strings.Join(thinking, ""),
		}, nil

	default:
		return ChatMessage{}, fmt.Errorf("unsupported role %q", msg.Role)
	}
}

// joinTextContent 将消息内容中的文本部分拼接为单个字符串
func joinTextContent(parts []llm.MessageContentPart) string {
	var texts []string
	for _, part := range parts {
		if part.IsText() {
			texts = append(texts, part.Text.Content)
		}
	}
	return strings.Join(texts, "")
}

// parseThink 解析 --think 参数值
func parseThink(think string) any {
	switch think {
	case "true":
		return true
	case "false":
		return false
	default:
		return think
	}
}
