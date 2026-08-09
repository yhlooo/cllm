package gemini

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
	Temperature      float64
	TopP             float64
	TopK             float64
	MaxOutputTokens  int64
	Stop             []string
	Seed             int64
	FrequencyPenalty float64
	PresencePenalty  float64
	ResponseMIMEType string
	CandidateCount   int64
	Thinking         bool
	ThinkingBudget   int64
}

var _ providers.RequestOptions = (*RequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	fs.Float64Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float64Var(&opts.TopP, "top-p", opts.TopP, "Top P")
	fs.Float64Var(&opts.TopK, "top-k", opts.TopK, "Top K")
	fs.Int64Var(&opts.MaxOutputTokens, "max-output-tokens", opts.MaxOutputTokens, "Max output tokens")
	fs.StringSliceVar(&opts.Stop, "stop", opts.Stop, "Stop sequences")
	fs.Int64Var(&opts.Seed, "seed", opts.Seed, "Seed")
	fs.Float64Var(&opts.FrequencyPenalty, "frequency-penalty", opts.FrequencyPenalty, "Frequency penalty")
	fs.Float64Var(&opts.PresencePenalty, "presence-penalty", opts.PresencePenalty, "Presence penalty")
	fs.StringVar(&opts.ResponseMIMEType, "response-mime-type", opts.ResponseMIMEType, "Response MIME type (text/plain, application/json)")
	fs.Int64Var(&opts.CandidateCount, "candidate-count", opts.CandidateCount, "Candidate count")
	fs.BoolVar(&opts.Thinking, "thinking", opts.Thinking, "Enable model thinking")
	fs.Int64Var(&opts.ThinkingBudget, "thinking-budget", opts.ThinkingBudget, "Thinking budget in tokens")
}
