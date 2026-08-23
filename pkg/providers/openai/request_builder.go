package openai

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

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/shared"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	oaiChatCompletionURI = "/chat/completions"
)

// NewRequestBuilder 创建 OpenAI 对话补全请求构造器
func NewRequestBuilder(reasoningContentField string) RequestBuilder {
	return RequestBuilder{reasoningContentField: reasoningContentField}
}

// RequestBuilder OpenAI 兼容请求构造器
type RequestBuilder struct {
	ctx                   context.Context
	url                   string
	apiKey                string
	extraHeader           http.Header
	reasoningContentField string

	params openai.ChatCompletionNewParams
	stream bool

	errors []error
}

var _ providers.RequestBuilder = RequestBuilder{}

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
	b.url = strings.TrimSuffix(baseURL, "/") + oaiChatCompletionURI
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
		desc := param.Opt[string]{}
		if tool.Description != "" {
			desc = param.NewOpt(tool.Description)
		}
		b.params.Tools = append(b.params.Tools, openai.ChatCompletionToolParam{
			Function: shared.FunctionDefinitionParam{
				Name:        tool.Name,
				Description: desc,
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
	oaiOpts, ok := opts.(*RequestOptions)
	if !ok {
		b.errors = append(b.errors, fmt.Errorf(
			"unknown options type: %T, expected be: %T",
			opts, &RequestOptions{},
		))
		return b
	}

	b.params.ReasoningEffort = openai.ReasoningEffort(oaiOpts.ReasoningEffort)

	if oaiOpts.MaxTokens != 0 {
		b.params.MaxTokens = param.NewOpt(oaiOpts.MaxTokens)
	}

	if oaiOpts.MaxCompletionTokens != 0 {
		b.params.MaxCompletionTokens = param.NewOpt(oaiOpts.MaxCompletionTokens)
	}

	if oaiOpts.PromptCacheKey != "" {
		b.params.PromptCacheKey = param.NewOpt(oaiOpts.PromptCacheKey)
	}

	if oaiOpts.Logprobs {
		b.params.Logprobs = param.NewOpt(true)
	}

	if oaiOpts.TopLogprobs != 0 {
		b.params.TopLogprobs = param.NewOpt(oaiOpts.TopLogprobs)
	}

	if oaiOpts.N != 0 {
		b.params.N = param.NewOpt(oaiOpts.N)
	}

	if oaiOpts.SafetyIdentifier != "" {
		b.params.SafetyIdentifier = param.NewOpt(oaiOpts.SafetyIdentifier)
	}

	if oaiOpts.Modalities != nil {
		b.params.Modalities = oaiOpts.Modalities
	}

	if oaiOpts.Stop != nil {
		switch len(oaiOpts.Stop) {
		case 0:
			b.params.Stop = openai.ChatCompletionNewParamsStopUnion{}
		case 1:
			b.params.Stop.OfString = param.NewOpt(oaiOpts.Stop[0])
		default:
			b.params.Stop.OfStringArray = oaiOpts.Stop
		}
	}

	// TODO: json-schema
	switch oaiOpts.ResponseFormat {
	case "text":
		b.params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfText: &openai.ResponseFormatTextParam{},
		}
	case "json":
		b.params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONObject: &openai.ResponseFormatJSONObjectParam{},
		}
	}

	if oaiOpts.Prediction != nil {
		switch len(oaiOpts.Prediction) {
		case 0:
			b.params.Prediction.Content = openai.ChatCompletionPredictionContentContentUnionParam{}
		case 1:
			b.params.Prediction.Content = openai.ChatCompletionPredictionContentContentUnionParam{
				OfString: param.NewOpt(oaiOpts.Prediction[0]),
			}
		default:
			parts := make([]openai.ChatCompletionContentPartTextParam, 0, len(oaiOpts.Prediction))
			for _, part := range oaiOpts.Prediction {
				parts = append(parts, openai.ChatCompletionContentPartTextParam{
					Text: part,
				})
			}
			b.params.Prediction.Content = openai.ChatCompletionPredictionContentContentUnionParam{
				OfArrayOfContentParts: parts,
			}
		}
	}

	if oaiOpts.Seed != 0 {
		b.params.Seed = param.NewOpt(oaiOpts.Seed)
	}

	if oaiOpts.FrequencyPenalty != 0 {
		b.params.FrequencyPenalty = param.NewOpt(oaiOpts.FrequencyPenalty)
	}

	if oaiOpts.PresencePenalty != 0 {
		b.params.PresencePenalty = param.NewOpt(oaiOpts.PresencePenalty)
	}

	if oaiOpts.Temperature != 0 {
		b.params.Temperature = param.NewOpt(oaiOpts.Temperature)
	}

	if oaiOpts.TopP != 0 {
		b.params.TopP = param.NewOpt(oaiOpts.TopP)
	}

	if oaiOpts.LogitBias != nil {
		b.params.LogitBias = oaiOpts.LogitBias
	}

	if oaiOpts.Store {
		b.params.Store = param.NewOpt(true)
	}

	if oaiOpts.ServiceTier != "" {
		b.params.ServiceTier = openai.ChatCompletionNewParamsServiceTier(oaiOpts.ServiceTier)
	}

	if oaiOpts.StreamIncludeUsage {
		b.params.StreamOptions.IncludeUsage = param.NewOpt(true)
	}

	if oaiOpts.Metadata != nil {
		b.params.Metadata = oaiOpts.Metadata
	}

	return b
}

// WithMessages 带上消息
func (b RequestBuilder) WithMessages(messages ...llm.Message) providers.RequestBuilder {
	for _, msg := range messages {
		oaiMsg, err := b.newOpenAIMessage(msg)
		if err != nil {
			b.errors = append(b.errors, err)
			continue
		}
		b.params.Messages = append(b.params.Messages, oaiMsg)
	}
	return b
}

// BuildBody 构建请求体内容
func (b RequestBuilder) BuildBody() (any, error) {
	params := b.params
	params.SetExtraFields(map[string]any{
		"stream": b.stream,
	})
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

func (b RequestBuilder) newOpenAIMessage(msg llm.Message) (openai.ChatCompletionMessageParamUnion, error) {
	switch msg.Role {
	case llm.RoleSystem:
		switch len(msg.Content) {
		case 0:
			return openai.SystemMessage(""), nil
		case 1:
			if !msg.Content[0].IsText() {
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("system message only support text content")
			}
			return openai.SystemMessage(msg.Content[0].Text.Content), nil
		}

		parts := make([]openai.ChatCompletionContentPartTextParam, 0, len(msg.Content))
		for _, part := range msg.Content {
			if !part.IsText() {
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("system message only support text content")
			}
			parts = append(parts, openai.ChatCompletionContentPartTextParam{
				Text: part.Text.Content,
			})
		}
		return openai.SystemMessage(parts), nil

	case llm.RoleUser:
		if len(msg.Content) == 0 {
			return openai.UserMessage(""), nil
		}
		if len(msg.Content) == 1 && msg.Content[0].IsText() {
			return openai.UserMessage(msg.Content[0].Text.Content), nil
		}

		parts := make([]openai.ChatCompletionContentPartUnionParam, 0, len(msg.Content))
		for _, part := range msg.Content {
			if part.IsText() {
				parts = append(parts, openai.TextContentPart(part.Text.Content))
				continue
			}
			if !part.IsBlob() {
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("unsupported user message content")
			}

			blob := part.Blob

			if strings.HasPrefix(blob.MediaType, "image/") {
				// 图片
				parts = append(parts, openai.ImageContentPart(
					openai.ChatCompletionContentPartImageImageURLParam{
						URL: "data:" + blob.MediaType + ";base64," + base64.StdEncoding.EncodeToString(blob.Content),
					},
				))
			} else if strings.HasPrefix(blob.MediaType, "audio/") {
				// 音频
				format := openai.ChatCompletionAudioParamFormat("")
				switch blob.MediaType {
				case "audio/mpeg":
					format = openai.ChatCompletionAudioParamFormatMP3
				case "audio/wav", "audio/vnd.wave":
					format = openai.ChatCompletionAudioParamFormatWAV
				default:
					// TODO: 转为 mp3
					return openai.ChatCompletionMessageParamUnion{},
						fmt.Errorf(
							"unsupported audio type: %q (must be 'audio/mpeg' or 'audio/wav')",
							blob.MediaType,
						)
				}
				parts = append(parts, openai.InputAudioContentPart(
					openai.ChatCompletionContentPartInputAudioInputAudioParam{
						Format: string(format),
						Data:   base64.StdEncoding.EncodeToString(blob.Content),
					},
				))
			} else {
				// 文件
				parts = append(parts, openai.FileContentPart(
					openai.ChatCompletionContentPartFileFileParam{
						Filename: param.NewOpt(blob.Filename),
						FileData: param.NewOpt(
							"data:" + blob.MediaType + ";base64," + base64.StdEncoding.EncodeToString(blob.Content),
						),
					},
				))
			}
		}
		return openai.UserMessage(parts), nil

	case llm.RoleAssistant:
		if len(msg.Content) == 0 {
			return openai.AssistantMessage(""), nil
		}
		if len(msg.Content) == 1 && msg.Content[0].IsText() {
			return openai.AssistantMessage(msg.Content[0].Text.Content), nil
		}

		var content strings.Builder
		var reasoningContent strings.Builder
		var toolCalls []openai.ChatCompletionMessageToolCallParam
		var refusal param.Opt[string]
		for _, part := range msg.Content {
			switch {
			case part.IsReasoning():
				reasoningContent.WriteString(part.Reasoning.Content)
			case part.IsText():
				content.WriteString(part.Text.Content)
			case part.IsRefusal():
				refusal = param.NewOpt(part.Refusal.Content)
			case part.IsToolCall():
				if part.ToolCall.ID != "" {
					toolCalls = append(toolCalls, openai.ChatCompletionMessageToolCallParam{
						ID: part.ToolCall.ID,
						Function: openai.ChatCompletionMessageToolCallFunctionParam{
							Name:      part.ToolCall.Name,
							Arguments: part.ToolCall.Arguments,
						},
					})
				} else if len(toolCalls) > 0 {
					toolCalls[len(toolCalls)-1].Function.Arguments += part.ToolCall.Arguments
				}
			default:
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("assistant message only support text content")
			}
		}

		am := openai.ChatCompletionAssistantMessageParam{
			Refusal:   refusal,
			ToolCalls: toolCalls,
			Content: openai.ChatCompletionAssistantMessageParamContentUnion{
				OfString: param.NewOpt(content.String()),
			},
		}
		if b.reasoningContentField != "" {
			am.SetExtraFields(map[string]any{b.reasoningContentField: reasoningContent.String()})
		}

		return openai.ChatCompletionMessageParamUnion{
			OfAssistant: &am,
		}, nil

	case llm.RoleTool:
		switch len(msg.Content) {
		case 0:
			return openai.ToolMessage("", msg.ToolCallID), nil
		case 1:
			if !msg.Content[0].IsText() {
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("tool message only support text content")
			}
			return openai.ToolMessage(msg.Content[0].Text.Content, msg.ToolCallID), nil
		}

		parts := make([]openai.ChatCompletionContentPartTextParam, 0, len(msg.Content))
		for _, part := range msg.Content {
			if !part.IsText() {
				return openai.ChatCompletionMessageParamUnion{},
					fmt.Errorf("tool message only support text content")
			}
			parts = append(parts, openai.ChatCompletionContentPartTextParam{
				Text: part.Text.Content,
			})
		}
		return openai.ToolMessage(parts, msg.ToolCallID), nil
	}

	return openai.ChatCompletionMessageParamUnion{}, fmt.Errorf("unsupported role %q", msg.Role)
}
