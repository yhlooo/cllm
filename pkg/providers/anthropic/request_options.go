package anthropic

import (
	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	// DefaultAnthropicVersion 默认 Anthropic API 版本
	DefaultAnthropicVersion = "2023-06-01"
	// DefaultMaxTokens 默认最大输出 token 数（Anthropic API 必填）
	DefaultMaxTokens = 4096
)

// NewRequestOptions 创建基于默认值的请求选项
func NewRequestOptions() *RequestOptions {
	return &RequestOptions{
		AnthropicVersion: DefaultAnthropicVersion,
		MaxTokens:        DefaultMaxTokens,
	}
}

// RequestOptions 请求选项
type RequestOptions struct {
	AnthropicVersion string
	AnthropicBeta    string
	MaxTokens        int64
	Temperature      float64
	TopP             float64
	TopK             int64
	Stop             []string
	Thinking         bool
	ThinkingBudget   int64
}

var _ providers.RequestOptions = (*RequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&opts.AnthropicVersion, "anthropic-version", opts.AnthropicVersion, "Anthropic API version")
	fs.StringVar(&opts.AnthropicBeta, "anthropic-beta", opts.AnthropicBeta, "Anthropic beta feature header")
	fs.Int64Var(&opts.MaxTokens, "max-tokens", opts.MaxTokens, "Max tokens")
	fs.Float64Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float64Var(&opts.TopP, "top-p", opts.TopP, "Top P")
	fs.Int64Var(&opts.TopK, "top-k", opts.TopK, "Top K")
	fs.StringSliceVar(&opts.Stop, "stop", opts.Stop, "Stop sequences")
	fs.BoolVar(&opts.Thinking, "thinking", opts.Thinking, "Enable extended thinking")
	fs.Int64Var(&opts.ThinkingBudget, "thinking-budget", opts.ThinkingBudget, "Thinking budget in tokens (min 1024)")
}
