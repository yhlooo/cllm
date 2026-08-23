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
	Temperature      float32
	TopP             float32
	TopK             float32
	MaxOutputTokens  int
	Stop             []string
	Seed             int
	FrequencyPenalty float32
	PresencePenalty  float32
	ResponseMIMEType string
	CandidateCount   int
	Thinking         bool
	ThinkingBudget   int
}

var _ providers.RequestOptions = (*RequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	fs.Float32Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float32Var(&opts.TopP, "top-p", opts.TopP, "Top P")
	fs.Float32Var(&opts.TopK, "top-k", opts.TopK, "Top K")
	fs.IntVar(&opts.MaxOutputTokens, "max-output-tokens", opts.MaxOutputTokens, "Max output tokens")
	fs.StringSliceVar(&opts.Stop, "stop", opts.Stop, "Stop sequences")
	fs.IntVar(&opts.Seed, "seed", opts.Seed, "Seed")
	fs.Float32Var(&opts.FrequencyPenalty, "frequency-penalty", opts.FrequencyPenalty, "Frequency penalty")
	fs.Float32Var(&opts.PresencePenalty, "presence-penalty", opts.PresencePenalty, "Presence penalty")
	fs.StringVar(&opts.ResponseMIMEType, "response-mime-type", opts.ResponseMIMEType, "Response MIME type (text/plain, application/json)")
	fs.IntVar(&opts.CandidateCount, "candidate-count", opts.CandidateCount, "Candidate count")
	fs.BoolVar(&opts.Thinking, "thinking", opts.Thinking, "Enable model thinking")
	fs.IntVar(&opts.ThinkingBudget, "thinking-budget", opts.ThinkingBudget, "Thinking budget in tokens")
}
