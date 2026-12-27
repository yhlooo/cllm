package responses

import (
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/providers"
)

// DefaultBaseURL OpenAI API 默认请求 URL 前缀
const DefaultBaseURL = "https://api.openai.com/v1"

// providerOptions Responses 供应商选项。请求参数由 RequestOptions 统一管理。
type providerOptions struct{}

// AddFlags 绑定供应商选项到命令行 flags
func (*providerOptions) AddFlags(*pflag.FlagSet) {}

// Provider OpenAI Responses API 供应商
//
// 使用 POST /responses 接口
type Provider struct{}

var _ providers.Provider = (*Provider)(nil)

// Name 返回供应商名
func (*Provider) Name() string {
	return "OpenAI Responses"
}

// DefaultBaseURL 返回供应商默认请求 URL 前缀
func (*Provider) DefaultBaseURL() string {
	return DefaultBaseURL
}

// NewOptions 创建供应商选项
func (*Provider) NewOptions() providers.ProviderOptions {
	return &providerOptions{}
}

// SetOptions 设置供应商选项
func (*Provider) SetOptions(opts providers.ProviderOptions) error {
	if _, ok := opts.(*providerOptions); !ok {
		return fmt.Errorf("unknown provider options type: %T", opts)
	}
	return nil
}

// NewRequestOptions 创建请求选项
func (*Provider) NewRequestOptions() providers.RequestOptions {
	return &RequestOptions{}
}

// NewRequestBuilder 创建请求构造器
func (*Provider) NewRequestBuilder() providers.RequestBuilder {
	return &RequestBuilder{}
}

// NewDecoder 创建响应解码器
func (*Provider) NewDecoder(r io.Reader, stream bool) providers.Decoder {
	if stream {
		return newStreamDecoder(r)
	}
	return &responseDecoder{reader: r}
}

// NewFormatter 创建格式化器
func (*Provider) NewFormatter(
	w io.Writer,
	format providers.OutputFormat,
	showReasoning bool,
) (providers.Formatter, error) {
	switch format {
	case providers.FormatJSON:
		return providers.JSONFormatter{Writer: w}, nil
	case providers.FormatRaw:
		return providers.RawFormatter{Writer: w}, nil
	case providers.FormatHumanReadable:
		return &humanReadableFormatter{
			writer:        w,
			showReasoning: showReasoning,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported output format: %s", format)
	}
}

// RequestOptions Responses 请求选项。
type RequestOptions struct {
	MaxOutputTokens  int64
	ReasoningEffort  string
	ReasoningSummary string
	Temperature      float64
	TopP             float64
	Store            bool

	// 区分显式传入的零值与未设置的采样参数。
	flags *pflag.FlagSet
}

// AddFlags 绑定请求选项到命令行 flags
func (opts *RequestOptions) AddFlags(fs *pflag.FlagSet) {
	opts.flags = fs

	fs.Int64Var(&opts.MaxOutputTokens, "max-output-tokens", opts.MaxOutputTokens, "Max output tokens")
	fs.StringVar(&opts.ReasoningEffort, "reasoning-effort", opts.ReasoningEffort, "Reasoning effort")
	fs.StringVar(
		&opts.ReasoningSummary,
		"reasoning-summary",
		opts.ReasoningSummary,
		"Request a reasoning summary (auto, concise, detailed)",
	)

	fs.Float64Var(&opts.Temperature, "temperature", opts.Temperature, "Temperature")
	fs.Float64Var(&opts.TopP, "top-p", opts.TopP, "Top P")

	fs.BoolVar(&opts.Store, "store", opts.Store, "Store the response on the server")
}

// changed 判断调用方是否显式指定了该参数
func (opts *RequestOptions) changed(name string) bool {
	return opts.flags != nil && opts.flags.Changed(name)
}
