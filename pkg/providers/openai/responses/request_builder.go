package responses

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/responses"
	"github.com/openai/openai-go/shared"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
	"github.com/yhlooo/cllm/pkg/providers/openai/internal"
)

// RequestBuilder 构造 OpenAI Responses 请求。
type RequestBuilder struct {
	ctx     context.Context
	url     string
	apiKey  string
	headers http.Header

	params responses.ResponseNewParams
	stream bool

	// WithOptions 和 WithMessages 中的错误在构建请求时统一返回。
	err error
}

var _ providers.RequestBuilder = (*RequestBuilder)(nil)

// WithContext 带上上下文
func (b *RequestBuilder) WithContext(ctx context.Context) providers.RequestBuilder {
	b.ctx = ctx
	return b
}

// WithURL 指定完整请求 URL，优先于 URL 前缀
func (b *RequestBuilder) WithURL(url string) providers.RequestBuilder {
	if url != "" {
		b.url = url
	}
	return b
}

// WithBaseURL 带上 URL 前缀并追加 /responses
func (b *RequestBuilder) WithBaseURL(baseURL string) providers.RequestBuilder {
	if baseURL != "" {
		b.url = strings.TrimSuffix(baseURL, "/") + "/responses"
	}
	return b
}

// WithAPIKey 带上认证 API Key
func (b *RequestBuilder) WithAPIKey(apiKey string) providers.RequestBuilder {
	b.apiKey = apiKey
	return b
}

// WithHeader 带上请求头
func (b *RequestBuilder) WithHeader(key, value string) providers.RequestBuilder {
	if b.headers == nil {
		b.headers = make(http.Header)
	}
	b.headers.Add(key, value)
	return b
}

// WithModel 带上模型名
func (b *RequestBuilder) WithModel(model string) providers.RequestBuilder {
	b.params.Model = model
	return b
}

// WithTools 带上可用工具
func (b *RequestBuilder) WithTools(tools []llm.ToolDesc) providers.RequestBuilder {
	for _, tool := range tools {
		// 无参数的工具也需要提供对象类型的 JSON Schema。
		schema := tool.InputSchema
		if schema == nil {
			schema = map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			}
		}

		// MCP 工具的参数约束由各工具定义，使用非严格模式。
		fn := responses.ToolParamOfFunction(tool.Name, schema, false)
		if tool.Description != "" {
			fn.OfFunction.Description = param.NewOpt(tool.Description)
		}

		b.params.Tools = append(b.params.Tools, fn)
	}
	return b
}

// WithStream 设置流式输出开关
func (b *RequestBuilder) WithStream(enabled bool) providers.RequestBuilder {
	b.stream = enabled
	return b
}

// WithOptions 带上指定请求选项
func (b *RequestBuilder) WithOptions(opts providers.RequestOptions) providers.RequestBuilder {
	o, ok := opts.(*RequestOptions)
	if !ok {
		b.err = fmt.Errorf("unknown request options type: %T", opts)
		return b
	}

	b.params.Store = param.NewOpt(o.Store)

	if o.MaxOutputTokens != 0 {
		b.params.MaxOutputTokens = param.NewOpt(o.MaxOutputTokens)
	}

	if o.Temperature != 0 || o.changed("temperature") {
		b.params.Temperature = param.NewOpt(o.Temperature)
	}

	if o.TopP != 0 || o.changed("top-p") {
		b.params.TopP = param.NewOpt(o.TopP)
	}

	b.params.Reasoning.Effort = shared.ReasoningEffort(o.ReasoningEffort)
	b.params.Reasoning.Summary = shared.ReasoningSummary(o.ReasoningSummary)
	return b
}

// WithMessages 按顺序追加会话消息
func (b *RequestBuilder) WithMessages(messages ...llm.Message) providers.RequestBuilder {
	for _, msg := range messages {
		if b.err != nil {
			break
		}
		b.err = b.appendMessage(msg)
	}
	return b
}

// BuildBody 构建请求体内容
func (b *RequestBuilder) BuildBody() (any, error) {
	if b.err != nil {
		return nil, b.err
	}

	params := b.params
	if len(params.Input.OfInputItemList) == 0 {
		return nil, errors.New("responses requires an input message")
	}

	// 无服务端存储时，推理模型需要加密内容来继续工具调用和多轮对话。
	needsReasoningContext := len(params.Tools) > 0 ||
		params.Reasoning.Effort != "" ||
		params.Reasoning.Summary != ""

	if !params.Store.Value && needsReasoningContext {
		params.Include = []responses.ResponseIncludable{
			responses.ResponseIncludableReasoningEncryptedContent,
		}
	}

	params.SetExtraFields(map[string]any{
		"stream": b.stream,
	})
	return params, nil
}

// Build 构建请求
func (b *RequestBuilder) Build() (*http.Request, error) {
	body, err := b.BuildBody()
	if err != nil {
		return nil, err
	}

	return internal.BuildRequest(b.ctx, b.url, b.apiKey, b.headers, body)
}
