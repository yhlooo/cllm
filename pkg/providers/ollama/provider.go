package ollama

import (
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	// ProviderName 供应商名
	ProviderName = "Ollama"
	// DefaultBaseURL 默认请求 URL 前缀
	DefaultBaseURL = "http://localhost:11434"
)

// providerOptions Ollama API 供应商选项
type providerOptions struct{}

var _ providers.ProviderOptions = (*providerOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts providerOptions) AddFlags(_ *pflag.FlagSet) {}

// Provider Ollama API 供应商
//
// 使用 POST /api/chat 接口
type Provider struct {
	opts providerOptions
}

var _ providers.Provider = (*Provider)(nil)

// Name 返回供应商名
func (*Provider) Name() string {
	return ProviderName
}

// DefaultBaseURL 默认请求 URL 前缀
func (*Provider) DefaultBaseURL() string {
	return DefaultBaseURL
}

// NewOptions 创建供应商选项
func (*Provider) NewOptions() providers.ProviderOptions {
	return &providerOptions{}
}

// SetOptions 设置供应商选项
func (p *Provider) SetOptions(opts providers.ProviderOptions) error {
	oOpts, ok := opts.(*providerOptions)
	if !ok {
		return fmt.Errorf("unknown options type: %T, expected be: %T", opts, &providerOptions{})
	}
	p.opts = *oOpts
	return nil
}

// NewRequestOptions 创建一个请求选项
func (*Provider) NewRequestOptions() providers.RequestOptions {
	return NewRequestOptions()
}

// NewRequestBuilder 创建请求构造器
func (p *Provider) NewRequestBuilder() providers.RequestBuilder {
	return NewRequestBuilder()
}

// NewDecoder 创建解码器
func (p *Provider) NewDecoder(r io.Reader, stream bool) providers.Decoder {
	if stream {
		return NewChatChunkDecoder(r)
	}
	return &ChatResponseDecoder{Reader: r}
}

// NewFormatter 创建格式化器
func (p *Provider) NewFormatter(
	w io.Writer,
	format providers.OutputFormat,
	showReasoningContent bool,
) (providers.Formatter, error) {
	switch format {
	case providers.FormatJSON:
		return providers.JSONFormatter{Writer: w}, nil
	case providers.FormatRaw:
		return providers.RawFormatter{Writer: w}, nil
	case providers.FormatHumanReadable:
		return &HumanReadableFormatter{
			Writer:               w,
			ShowReasoningContent: showReasoningContent,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported output format: %s", format)
	}
}
