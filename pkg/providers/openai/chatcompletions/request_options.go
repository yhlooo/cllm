package chatcompletions

import (
	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/providers"
)

// NewRequestOptions 创建基于默认值的请求选项
func NewRequestOptions() *RequestOptions {
	return &RequestOptions{}
}

// RequestOptions 请求选项
type RequestOptions struct {
	ReasoningEffort     string
	MaxTokens           int64
	MaxCompletionTokens int64
	PromptCacheKey      string
	Logprobs            bool
	TopLogprobs         int64
	N                   int64
	SafetyIdentifier    string
	Modalities          []string
	Stop                []string
	ResponseFormat      string
	Seed                int64
	FrequencyPenalty    float64
	PresencePenalty     float64
	Temperature         float64
	TopP                float64
	LogitBias           map[string]int64
	Store               bool
	ServiceTier         string
	StreamIncludeUsage  bool
	Prediction          []string
	Metadata            map[string]string
}

var _ providers.RequestOptions = (*RequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&opts.ReasoningEffort, "reasoning-effort", opts.ReasoningEffort, "Reasoning Effort")
	fs.Int64Var(&opts.MaxTokens, "max-tokens", opts.MaxTokens, "Max tokens")
	fs.Int64Var(&opts.MaxCompletionTokens, "max-completion-tokens", opts.MaxCompletionTokens, "Max completion tokens")
	fs.StringVar(&opts.PromptCacheKey, "prompt-cache-key", opts.PromptCacheKey, "Prompt cache key")
	fs.BoolVar(&opts.Logprobs, "logprobs", opts.Logprobs, "Enable logprobs")
	fs.Int64Var(&opts.TopLogprobs, "top-logprobs", opts.TopLogprobs, "Top logprobs")
	fs.Int64Var(&opts.N, "n", opts.N, "Number of completions")
	fs.StringVar(&opts.SafetyIdentifier, "safety-identifier", opts.SafetyIdentifier, "Safety identifier")
	fs.StringSliceVar(&opts.Modalities, "modalities", opts.Modalities, "Modalities")
	fs.StringSliceVar(&opts.Stop, "stop", opts.Stop, "Stop sequences")
	fs.StringVar(&opts.ResponseFormat, "response-format", opts.ResponseFormat, "Response format (text, json)")
	fs.Int64Var(&opts.Seed, "seed", opts.Seed, "Seed")
	fs.Float64Var(&opts.FrequencyPenalty, "frequency-penalty", opts.FrequencyPenalty, "Frequency penalty")
	fs.Float64Var(&opts.PresencePenalty, "presence-penalty", opts.PresencePenalty, "Presence penalty")
	fs.Float64Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float64Var(&opts.TopP, "top-p", opts.TopP, "Top P")
	fs.BoolVar(&opts.Store, "store", opts.Store, "Store completion")
	fs.StringVar(&opts.ServiceTier, "service-tier", opts.ServiceTier, "Service tier")
	fs.BoolVar(&opts.StreamIncludeUsage, "stream-include-usage", opts.StreamIncludeUsage, "Include usage in stream")
	fs.StringSliceVar(&opts.Prediction, "prediction", opts.Prediction, "Prediction content")

	// TODO: LogitBias / Metadata
}
