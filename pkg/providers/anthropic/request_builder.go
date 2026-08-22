package anthropic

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

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/param"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	anthropicMessagesURI = "/v1/messages"
)

// NewRequestBuilder 创建 Anthropic Messages API 请求构造器
func NewRequestBuilder() *RequestBuilder {
	return &RequestBuilder{}
}

// RequestBuilder Anthropic Messages API 请求构造器
type RequestBuilder struct {
	ctx         context.Context
	url         string
	apiKey      string
	extraHeader http.Header

	systemBlocks     []anthropic.TextBlockParam
	messages         []anthropic.MessageParam
	model            anthropic.Model
	maxTokens        int64
	temperature      param.Opt[float64]
	topP             param.Opt[float64]
	topK             param.Opt[int64]
	stopSeqs         []string
	thinking         anthropic.ThinkingConfigParamUnion
	anthropicVersion string
	anthropicBeta    string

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

// WithBaseURL 带上 URL 前缀，自动拼接 /v1/messages
func (b RequestBuilder) WithBaseURL(baseURL string) providers.RequestBuilder {
	if baseURL == "" {
		return b
	}
	b.url = strings.TrimSuffix(baseURL, "/") + anthropicMessagesURI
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
	b.model = model
	return b
}

// WithTools 带上可用工具
func (b RequestBuilder) WithTools(_ []llm.ToolDesc) providers.RequestBuilder {
	// TODO: ...
	return b
}

// WithStream 带上指定流式模式开关
func (b RequestBuilder) WithStream(enabled bool) providers.RequestBuilder {
	b.stream = enabled
	return b
}

// WithOptions 带上指定请求选项
func (b RequestBuilder) WithOptions(opts providers.RequestOptions) providers.RequestBuilder {
	aOpts, ok := opts.(*RequestOptions)
	if !ok {
		b.errors = append(b.errors, fmt.Errorf(
			"unknown options type: %T, expected be: %T",
			opts, &RequestOptions{},
		))
		return b
	}

	b.anthropicVersion = aOpts.AnthropicVersion
	b.anthropicBeta = aOpts.AnthropicBeta

	if aOpts.MaxTokens != 0 {
		b.maxTokens = aOpts.MaxTokens
	}
	if aOpts.Temperature != 0 {
		b.temperature = param.NewOpt(aOpts.Temperature)
	}
	if aOpts.TopP != 0 {
		b.topP = param.NewOpt(aOpts.TopP)
	}
	if aOpts.TopK != 0 {
		b.topK = param.NewOpt(aOpts.TopK)
	}
	if len(aOpts.Stop) > 0 {
		b.stopSeqs = aOpts.Stop
	}

	// 思考配置
	if aOpts.Thinking || aOpts.ThinkingBudget > 0 {
		enabledCfg := &anthropic.ThinkingConfigEnabledParam{
			BudgetTokens: aOpts.ThinkingBudget,
		}
		b.thinking = anthropic.ThinkingConfigParamUnion{
			OfEnabled: enabledCfg,
		}
	}

	return b
}

// WithMessages 带上消息
func (b RequestBuilder) WithMessages(messages ...llm.Message) providers.RequestBuilder {
	for _, msg := range messages {
		switch msg.Role {
		case llm.RoleSystem:
			// 系统消息提取到顶级 system 字段
			for _, part := range msg.Content {
				if part.IsText() {
					b.systemBlocks = append(b.systemBlocks, anthropic.TextBlockParam{
						Text: part.Text.Content,
					})
				} else if part.IsRefusal() {
					b.systemBlocks = append(b.systemBlocks, anthropic.TextBlockParam{
						Text: part.Refusal.Content,
					})
				}
			}
		case llm.RoleUser:
			m, err := newAnthropicUserMessage(msg)
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			b.messages = append(b.messages, m)
		case llm.RoleAssistant:
			m, err := newAnthropicAssistantMessage(msg)
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			b.messages = append(b.messages, m)
		case llm.RoleTool:
			b.errors = append(b.errors, fmt.Errorf("tool role is not supported for Anthropic"))
		default:
			b.errors = append(b.errors, fmt.Errorf("unsupported role %q", msg.Role))
		}
	}
	return b
}

// newAnthropicUserMessage 将内部用户消息转为 Anthropic MessageParam
func newAnthropicUserMessage(msg llm.Message) (anthropic.MessageParam, error) {
	if len(msg.Content) == 0 {
		return anthropic.MessageParam{}, nil
	}
	if len(msg.Content) == 1 && msg.Content[0].IsText() {
		return anthropic.NewUserMessage(anthropic.NewTextBlock(msg.Content[0].Text.Content)), nil
	}

	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(msg.Content))
	for _, part := range msg.Content {
		switch {
		case part.IsText():
			blocks = append(blocks, anthropic.NewTextBlock(part.Text.Content))
		case part.IsBlob():
			blob := part.Blob
			if strings.HasPrefix(blob.MediaType, "image/") {
				blocks = append(blocks, anthropic.NewImageBlockBase64(
					blob.MediaType,
					base64.StdEncoding.EncodeToString(blob.Content),
				))
			} else {
				return anthropic.MessageParam{},
					fmt.Errorf("unsupported blob media type: %q (only image/* is supported)", blob.MediaType)
			}
		default:
			return anthropic.MessageParam{},
				fmt.Errorf("unsupported user message content part")
		}
	}

	return anthropic.NewUserMessage(blocks...), nil
}

// newAnthropicAssistantMessage 将内部助手消息转为 Anthropic MessageParam
func newAnthropicAssistantMessage(msg llm.Message) (anthropic.MessageParam, error) {
	if len(msg.Content) == 0 {
		return anthropic.MessageParam{}, nil
	}

	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(msg.Content))
	for _, part := range msg.Content {
		switch {
		case part.IsText():
			blocks = append(blocks, anthropic.NewTextBlock(part.Text.Content))
		case part.IsRefusal():
			blocks = append(blocks, anthropic.NewTextBlock(part.Refusal.Content))
		case part.IsReasoning():
			// 推理内容暂时跳过，内部 MessageContentPart 不存储 thinking signature
		default:
			return anthropic.MessageParam{},
				fmt.Errorf("unsupported assistant message content part")
		}
	}

	return anthropic.NewAssistantMessage(blocks...), nil
}

// BuildBody 构建请求体内容
func (b RequestBuilder) BuildBody() (any, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}

	params := anthropic.MessageNewParams{
		Model:     b.model,
		Messages:  b.messages,
		MaxTokens: b.maxTokens,
	}

	// 系统消息
	if len(b.systemBlocks) > 0 {
		params.System = b.systemBlocks
	}

	// 采样参数
	params.Temperature = b.temperature
	params.TopP = b.topP
	params.TopK = b.topK

	// 停止序列
	if len(b.stopSeqs) > 0 {
		params.StopSequences = b.stopSeqs
	}

	// 思考配置
	params.Thinking = b.thinking

	// MessageNewParams 有自定义 MarshalJSON，无法通过 struct 嵌入注入额外字段，
	// 因此先 marshal 再注入 "stream": true
	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode params to json error: %w", err)
	}

	if b.stream {
		paramsRaw = bytes.TrimRight(paramsRaw, " \t\r\n}")
		paramsRaw = append(paramsRaw, []byte(`, "stream": true}`)...)
	}

	return json.RawMessage(paramsRaw), nil
}

// Build 构建请求
func (b RequestBuilder) Build() (*http.Request, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}

	bodyData, err := b.BuildBody()
	if err != nil {
		return nil, err
	}

	// BuildBody 返回 json.RawMessage，直接 marshal 就是原始字节
	paramsRaw, err := json.Marshal(bodyData)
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

	// Anthropic 使用 x-api-key header
	if b.apiKey != "" {
		req.Header.Set("x-api-key", b.apiKey)
	}

	// anthropic-version header
	if b.anthropicVersion != "" {
		req.Header.Set("anthropic-version", b.anthropicVersion)
	}

	// anthropic-beta header（可选）
	if b.anthropicBeta != "" {
		req.Header.Set("anthropic-beta", b.anthropicBeta)
	}

	maps.Copy(req.Header, b.extraHeader)

	return req, nil
}
