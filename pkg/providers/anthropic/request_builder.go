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
	"github.com/anthropics/anthropic-sdk-go/shared/constant"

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
	tools            []anthropic.ToolUnionParam
	model            anthropic.Model
	maxTokens        int64
	temperature      param.Opt[float64]
	topP             param.Opt[float64]
	topK             param.Opt[int64]
	stopSeqs         []string
	thinking         anthropic.ThinkingConfigParamUnion
	anthropicVersion string
	anthropicBeta    string

	// pendingToolResults 待回传的工具结果块，构建请求时合并为一条 user 消息
	pendingToolResults []anthropic.ContentBlockParamUnion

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
func (b RequestBuilder) WithTools(tools []llm.ToolDesc) providers.RequestBuilder {
	for _, tool := range tools {
		inputSchema, err := newAnthropicToolInputSchema(tool.InputSchema)
		if err != nil {
			b.errors = append(b.errors, fmt.Errorf(
				"convert tool %q input schema error: %w",
				tool.Name, err,
			))
			continue
		}

		toolParam := anthropic.ToolParam{
			Name:        tool.Name,
			InputSchema: inputSchema,
		}
		if tool.Description != "" {
			toolParam.Description = param.NewOpt(tool.Description)
		}

		b.tools = append(b.tools, anthropic.ToolUnionParam{
			OfTool: &toolParam,
		})
	}
	return b
}

// newAnthropicToolInputSchema 将 JSON Schema 转换为 Anthropic 工具输入 Schema
func newAnthropicToolInputSchema(schema map[string]any) (anthropic.ToolInputSchemaParam, error) {
	ret := anthropic.ToolInputSchemaParam{
		ExtraFields: map[string]any{},
	}
	for key, value := range schema {
		switch key {
		case "properties":
			ret.Properties = value
		case "required":
			required, ok := value.([]any)
			if !ok {
				return anthropic.ToolInputSchemaParam{},
					fmt.Errorf("field %q must be an array", key)
			}
			for _, item := range required {
				name, ok := item.(string)
				if !ok {
					return anthropic.ToolInputSchemaParam{},
						fmt.Errorf("field %q items must be string", key)
				}
				ret.Required = append(ret.Required, name)
			}
		case "type":
			typ, ok := value.(string)
			if !ok {
				return anthropic.ToolInputSchemaParam{},
					fmt.Errorf("field %q must be a string", key)
			}
			ret.Type = constant.Object(typ)
		default:
			ret.ExtraFields[key] = value
		}
	}
	return ret, nil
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
		// 工具结果必须合并为紧跟在含 tool_use 块的 assistant 消息之后的一条 user 消息，
		// 因此处理任何其它消息前先冲刷累积的工具结果
		if msg.Role != llm.RoleTool && len(b.pendingToolResults) > 0 {
			b.messages = append(b.messages, anthropic.NewUserMessage(b.pendingToolResults...))
			b.pendingToolResults = nil
		}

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
			// 工具调用结果以 tool_result 块形式回传，必须放在 user 消息中；
			// 多个结果合并到同一条 user 消息（连续 user 消息会被 API 拒绝）
			b.pendingToolResults = append(b.pendingToolResults, anthropic.NewToolResultBlock(
				msg.ToolCallID,
				joinTextContent(msg.Content),
				false,
			))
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
			// Anthropic API 不接受空文本块，跳过空文本
			// （工具调用合并后可能残留空的文本块）
			if part.Text.Content != "" {
				blocks = append(blocks, anthropic.NewTextBlock(part.Text.Content))
			}
		case part.IsRefusal():
			blocks = append(blocks, anthropic.NewTextBlock(part.Refusal.Content))
		case part.IsReasoning():
			// 推理内容暂时跳过，内部 MessageContentPart 不存储 thinking signature
		case part.IsToolCall():
			// 工具调用参数为空时按空对象处理（tool_use 块的 input 字段为必填）
			input := json.RawMessage(part.ToolCall.Arguments)
			if len(input) == 0 || string(input) == "null" {
				input = json.RawMessage("{}")
			}
			blocks = append(blocks, anthropic.NewToolUseBlock(
				part.ToolCall.ID,
				input,
				part.ToolCall.Name,
			))
		default:
			return anthropic.MessageParam{},
				fmt.Errorf("unsupported assistant message content part")
		}
	}

	return anthropic.NewAssistantMessage(blocks...), nil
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

// BuildBody 构建请求体内容
func (b RequestBuilder) BuildBody() (any, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}

	// 冲刷剩余的工具结果（工具结果可能是请求的最后一条消息）
	if len(b.pendingToolResults) > 0 {
		b.messages = append(b.messages, anthropic.NewUserMessage(b.pendingToolResults...))
		b.pendingToolResults = nil
	}

	params := anthropic.MessageNewParams{
		Model:     b.model,
		Messages:  b.messages,
		MaxTokens: b.maxTokens,
	}

	// 工具
	params.Tools = b.tools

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
