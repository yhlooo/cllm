package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	geminiGenerateContentURI       = "/models/%s:generateContent"
	geminiStreamGenerateContentURI = "/models/%s:streamGenerateContent?alt=sse"
)

// geminiRequest Gemini generateContent REST API 请求体
type geminiRequest struct {
	Contents          []*genai.Content       `json:"contents,omitempty"`
	SystemInstruction *genai.Content         `json:"systemInstruction,omitempty"`
	Tools             []*genai.Tool          `json:"tools,omitempty"`
	SafetySettings    []*genai.SafetySetting `json:"safetySettings,omitempty"`
	GenerationConfig  *generationConfig      `json:"generationConfig,omitempty"`
}

// generationConfig Gemini generationConfig REST API 嵌套对象
type generationConfig struct {
	Temperature                *float32                        `json:"temperature,omitempty"`
	TopP                       *float32                        `json:"topP,omitempty"`
	TopK                       *float32                        `json:"topK,omitempty"`
	CandidateCount             int                             `json:"candidateCount,omitempty"`
	MaxOutputTokens            int                             `json:"maxOutputTokens,omitempty"`
	StopSequences              []string                        `json:"stopSequences,omitempty"`
	ResponseLogprobs           bool                            `json:"responseLogprobs,omitempty"`
	Logprobs                   *int                            `json:"logprobs,omitempty"`
	PresencePenalty            *float32                        `json:"presencePenalty,omitempty"`
	FrequencyPenalty           *float32                        `json:"frequencyPenalty,omitempty"`
	Seed                       *int                            `json:"seed,omitempty"`
	ResponseMIMEType           string                          `json:"responseMimeType,omitempty"`
	ResponseSchema             *genai.Schema                   `json:"responseSchema,omitempty"`
	ResponseJsonSchema         any                             `json:"responseJsonSchema,omitempty"`
	ResponseModalities         []string                        `json:"responseModalities,omitempty"`
	ThinkingConfig             *genai.ThinkingConfig           `json:"thinkingConfig,omitempty"`
	SpeechConfig               *genai.SpeechConfig             `json:"speechConfig,omitempty"`
	MediaResolution            genai.MediaResolution           `json:"mediaResolution,omitempty"`
	ImageConfig                *genai.ImageConfig              `json:"imageConfig,omitempty"`
	EnableEnhancedCivicAnswers *bool                           `json:"enableEnhancedCivicAnswers,omitempty"`
	AudioTranscriptionConfig   *genai.AudioTranscriptionConfig `json:"audioTranscriptionConfig,omitempty"`
}

// NewRequestBuilder 创建 Gemini 对话内容生成请求构造器
func NewRequestBuilder() *RequestBuilder {
	return &RequestBuilder{}
}

// RequestBuilder Gemini 对话内容生成请求构造器
type RequestBuilder struct {
	ctx         context.Context
	url         string
	baseURL     string
	apiKey      string
	model       string
	extraHeader http.Header

	// 请求体各部分
	contents          []*genai.Content
	systemInstruction *genai.Content
	tools             []*genai.Tool
	genConfig         *generationConfig
	safetySettings    []*genai.SafetySetting

	// 工具调用 ID 到工具名的映射（用于工具结果消息回传时关联名称）
	toolCallNames map[string]string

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

// WithBaseURL 带上 URL 前缀
func (b RequestBuilder) WithBaseURL(baseURL string) providers.RequestBuilder {
	if baseURL == "" {
		return b
	}
	b.baseURL = baseURL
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
	if model == "" {
		return b
	}
	b.model = model
	return b
}

// WithTools 带上可用工具
func (b RequestBuilder) WithTools(tools []llm.ToolDesc) providers.RequestBuilder {
	for _, tool := range tools {
		b.tools = append(b.tools, &genai.Tool{
			FunctionDeclarations: []*genai.FunctionDeclaration{
				{
					Name:                 tool.Name,
					Description:          tool.Description,
					ParametersJsonSchema: sanitizeInputSchema(tool.InputSchema),
				},
			},
		})
	}
	return b
}

// sanitizeInputSchema 清理 Gemini 无法正确解析的 JSON Schema 构造
//
// Gemini 3 系列模型对 parametersJsonSchema 中布尔值的 `additionalProperties: false` 支持不佳，
// 可能产生 MALFORMED_FUNCTION_CALL 结束原因
// （参考 https://discuss.ai.google.dev/t/function-call-tool-with-additionalproperties-in-parameters-json-schema-fail-with-malformed-function-call/119910 ），
// 因此递归移除这类字段。返回深拷贝，不改动入参。
func sanitizeInputSchema(schema map[string]any) map[string]any {
	if schema == nil {
		return nil
	}

	ret := make(map[string]any, len(schema))
	for key, value := range schema {
		switch key {
		case "additionalProperties":
			// 布尔 false 直接移除；对象形式的 schema 递归清理
			if nested, ok := value.(map[string]any); ok {
				ret[key] = sanitizeInputSchema(nested)
			}
		case "properties":
			props, ok := value.(map[string]any)
			if !ok {
				ret[key] = value
				continue
			}
			nested := make(map[string]any, len(props))
			for name, prop := range props {
				if propSchema, ok := prop.(map[string]any); ok {
					nested[name] = sanitizeInputSchema(propSchema)
				} else {
					nested[name] = prop
				}
			}
			ret[key] = nested
		default:
			ret[key] = value
		}
	}
	return ret
}

// WithStream 带上指定流式模式开关
func (b RequestBuilder) WithStream(enabled bool) providers.RequestBuilder {
	b.stream = enabled
	return b
}

// WithOptions 带上指定请求选项
func (b RequestBuilder) WithOptions(opts providers.RequestOptions) providers.RequestBuilder {
	gOpts, ok := opts.(*RequestOptions)
	if !ok {
		b.errors = append(b.errors, fmt.Errorf(
			"unknown options type: %T, expected be: %T",
			opts, &RequestOptions{},
		))
		return b
	}

	if b.genConfig == nil {
		b.genConfig = &generationConfig{}
	}

	if gOpts.Temperature != 0 {
		b.genConfig.Temperature = new(gOpts.Temperature)
	}
	if gOpts.TopP != 0 {
		b.genConfig.TopP = new(gOpts.TopP)
	}
	if gOpts.TopK != 0 {
		b.genConfig.TopK = new(gOpts.TopK)
	}
	if gOpts.MaxOutputTokens != 0 {
		b.genConfig.MaxOutputTokens = gOpts.MaxOutputTokens
	}
	if len(gOpts.Stop) > 0 {
		b.genConfig.StopSequences = gOpts.Stop
	}
	if gOpts.Seed != 0 {
		b.genConfig.Seed = new(gOpts.Seed)
	}
	if gOpts.FrequencyPenalty != 0 {
		b.genConfig.FrequencyPenalty = new(gOpts.FrequencyPenalty)
	}
	if gOpts.PresencePenalty != 0 {
		b.genConfig.PresencePenalty = new(gOpts.PresencePenalty)
	}
	if gOpts.ResponseMIMEType != "" {
		b.genConfig.ResponseMIMEType = gOpts.ResponseMIMEType
	}
	if gOpts.CandidateCount != 0 {
		b.genConfig.CandidateCount = gOpts.CandidateCount
	}

	// 思考配置
	if gOpts.Thinking || gOpts.ThinkingBudget > 0 {
		thinkingCfg := &genai.ThinkingConfig{
			IncludeThoughts: true,
		}
		if gOpts.ThinkingBudget > 0 {
			budget := int32(gOpts.ThinkingBudget)
			thinkingCfg.ThinkingBudget = &budget
		}
		b.genConfig.ThinkingConfig = thinkingCfg
	}

	return b
}

// WithMessages 带上消息
func (b RequestBuilder) WithMessages(messages ...llm.Message) providers.RequestBuilder {
	for _, msg := range messages {
		switch msg.Role {
		case llm.RoleSystem:
			content, err := convertMessageToContent(msg)
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			if content == nil {
				continue
			}
			// 合并到 systemInstruction
			if b.systemInstruction == nil {
				b.systemInstruction = content
			} else {
				b.systemInstruction.Parts = append(b.systemInstruction.Parts, content.Parts...)
			}
		case llm.RoleUser:
			content, err := convertMessageToContent(msg)
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			if content == nil {
				continue
			}
			content.Role = "user"
			b.contents = appendContent(b.contents, content)
		case llm.RoleAssistant:
			content, err := convertMessageToContent(msg)
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			if content == nil {
				continue
			}
			content.Role = "model"
			b.contents = appendContent(b.contents, content)

			// 记录工具调用 ID 到工具名的映射，供工具结果消息回传时关联名称
			if b.toolCallNames == nil {
				b.toolCallNames = make(map[string]string)
			}
			for _, part := range msg.Content {
				if part.IsToolCall() {
					b.toolCallNames[part.ToolCall.ID] = part.ToolCall.Name
				}
			}
		case llm.RoleTool:
			// 工具调用结果以 functionResponse 形式回传，必须放在 user 消息中
			content, err := toolResultToContent(msg, b.toolCallNames[msg.ToolCallID])
			if err != nil {
				b.errors = append(b.errors, err)
				continue
			}
			content.Role = "user"
			b.contents = appendContent(b.contents, content)
		default:
			b.errors = append(b.errors, fmt.Errorf("unsupported role %q", msg.Role))
		}
	}
	return b
}

// toolResultToContent 将工具结果消息转换为带 functionResponse 的 user 消息
func toolResultToContent(msg llm.Message, toolName string) (*genai.Content, error) {
	if toolName == "" {
		return nil, fmt.Errorf("tool name for tool call %q not found (missing assistant message with tool calls)", msg.ToolCallID)
	}

	text := joinTextContent(msg.Content)

	// 工具结果约定为 JSON 对象；非对象内容（纯文本、数组等）以 "output" 字段包装
	var response map[string]any
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		response = map[string]any{"output": text}
	}

	return &genai.Content{
		Parts: []*genai.Part{
			{
				FunctionResponse: &genai.FunctionResponse{
					ID:       msg.ToolCallID,
					Name:     toolName,
					Response: response,
				},
			},
		},
	}, nil
}

// convertMessageToContent 将内部 Message 转换为 genai.Content
func convertMessageToContent(msg llm.Message) (*genai.Content, error) {
	if len(msg.Content) == 0 {
		return nil, nil
	}

	var parts []*genai.Part
	for _, part := range msg.Content {
		switch {
		case part.IsText():
			// Gemini API 不接受空文本 part，跳过空文本
			// （工具调用合并后可能残留空的文本块）
			if part.Text.Content != "" {
				parts = append(parts, &genai.Part{Text: part.Text.Content})
			}
		case part.IsBlob():
			parts = append(parts, &genai.Part{
				InlineData: &genai.Blob{
					Data:     part.Blob.Content,
					MIMEType: part.Blob.MediaType,
				},
			})
		case part.IsRefusal():
			// Gemini 无 refusal 对应概念，转为普通文本
			parts = append(parts, &genai.Part{Text: part.Refusal.Content})
		case part.IsReasoning():
			// 思考内容作为 text 传回（可能需要 thought 标记，但 genai SDK 会自动处理）
			parts = append(parts, &genai.Part{Text: part.Reasoning.Content})
		case part.IsToolCall():
			// 工具调用转换为 functionCall part
			var args map[string]any
			if part.ToolCall.Arguments != "" {
				if err := json.Unmarshal([]byte(part.ToolCall.Arguments), &args); err != nil {
					return nil, fmt.Errorf(
						"invalid tool call %q arguments: %w",
						part.ToolCall.Name, err,
					)
				}
			}
			callPart := &genai.Part{
				FunctionCall: &genai.FunctionCall{
					ID:   part.ToolCall.ID,
					Name: part.ToolCall.Name,
					Args: args,
				},
				// Gemini 3 模型要求回传 functionCall 时携带 thoughtSignature
				ThoughtSignature: decodeThoughtSignature(part.ToolCall.Meta),
			}
			parts = append(parts, callPart)
		default:
			return nil, fmt.Errorf("unsupported message content part")
		}
	}

	if len(parts) == 0 {
		return nil, nil
	}

	return &genai.Content{Parts: parts}, nil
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

// appendContent 添加 Content 到列表，处理连续同角色合并
func appendContent(contents []*genai.Content, content *genai.Content) []*genai.Content {
	if len(contents) > 0 && contents[len(contents)-1].Role == content.Role {
		// 同角色合并
		contents[len(contents)-1].Parts = append(
			contents[len(contents)-1].Parts,
			content.Parts...,
		)
	} else {
		contents = append(contents, content)
	}
	return contents
}

// BuildBody 构建请求体内容
func (b RequestBuilder) BuildBody() (any, error) {
	if len(b.errors) > 0 {
		return nil, errors.Join(b.errors...)
	}

	return geminiRequest{
		Contents:          b.contents,
		SystemInstruction: b.systemInstruction,
		Tools:             b.tools,
		GenerationConfig:  b.genConfig,
		SafetySettings:    b.safetySettings,
	}, nil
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

	// 构造 URL，流式参数通过 query string 传递
	reqURL := b.url
	if reqURL == "" {
		if b.stream {
			reqURL = strings.TrimSuffix(b.baseURL, "/") + fmt.Sprintf(geminiStreamGenerateContentURI, b.model)
		} else {
			reqURL = strings.TrimSuffix(b.baseURL, "/") + fmt.Sprintf(geminiGenerateContentURI, b.model)
		}
	}

	req, err := http.NewRequestWithContext(b.ctx, http.MethodPost, reqURL, body)
	if err != nil {
		return req, err
	}

	req.Header.Set("Content-Type", "application/json")

	if b.apiKey != "" {
		req.Header.Set("X-Goog-Api-Key", b.apiKey)
	}
	maps.Copy(req.Header, b.extraHeader)

	return req, nil
}
