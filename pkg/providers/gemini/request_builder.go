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
	genConfig         *generationConfig
	safetySettings    []*genai.SafetySetting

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
		case llm.RoleTool:
			b.errors = append(b.errors, fmt.Errorf("tool role is not supported for Gemini"))
		default:
			b.errors = append(b.errors, fmt.Errorf("unsupported role %q", msg.Role))
		}
	}
	return b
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
			parts = append(parts, &genai.Part{Text: part.Text.Content})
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
		default:
			return nil, fmt.Errorf("unsupported message content part")
		}
	}

	if len(parts) == 0 {
		return nil, nil
	}

	return &genai.Content{Parts: parts}, nil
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
