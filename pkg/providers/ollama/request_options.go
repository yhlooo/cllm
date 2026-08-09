package ollama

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
	Format      string
	KeepAlive   string
	Think       string // "true"/"false" 或 "high"/"medium"/"low"/"max"
	Logprobs    bool
	TopLogprobs int

	// Options 子结构字段
	Temperature float64
	TopP        float64
	TopK        int64
	NumPredict  int64
	Stop        []string
	Seed        int64
}

var _ providers.RequestOptions = (*RequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&opts.Format, "format", opts.Format, "Response format ('json' or JSON schema)")
	fs.StringVar(&opts.KeepAlive, "keep-alive", opts.KeepAlive, "Duration to keep model in memory (e.g. 5m, 0)")
	fs.StringVar(&opts.Think, "think", opts.Think, "Thinking mode (true/false or high/medium/low/max)")
	fs.BoolVar(&opts.Logprobs, "logprobs", opts.Logprobs, "Return log probabilities of output tokens")
	fs.IntVar(&opts.TopLogprobs, "top-logprobs", opts.TopLogprobs, "Number of most likely tokens to return at each position")

	fs.Float64Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float64Var(&opts.TopP, "top-p", opts.TopP, "Top P")
	fs.Int64Var(&opts.TopK, "top-k", opts.TopK, "Top K")
	fs.Int64Var(&opts.NumPredict, "num-predict", opts.NumPredict, "Max number of tokens to predict")
	fs.StringSliceVar(&opts.Stop, "stop", opts.Stop, "Stop sequences")
	fs.Int64Var(&opts.Seed, "seed", opts.Seed, "Seed")
}
