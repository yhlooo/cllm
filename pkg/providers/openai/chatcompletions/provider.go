package chatcompletions

import (
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/providers"
)

const (
	ProviderName                 = "OpenAI"
	DefaultBaseURL               = "https://api.openai.com/v1"
	defaultReasoningContentField = "reasoning_content"
)

// Options OpenAI API 供应商选项
type Options struct {
	// 思考内容的字段名
	ReasoningContentField string
}

var _ providers.ProviderOptions = (*Options)(nil)

// AddFlags 绑定选项到命令行 flags
func (opts Options) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&opts.ReasoningContentField, "reasoning-field", opts.ReasoningContentField, "Reasoning content field")
}

// Provider OpenAI API 供应商
//
// 使用 POST /chat/completions 接口
type Provider struct {
	opts Options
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
	return &Options{ReasoningContentField: defaultReasoningContentField}
}

// SetOptions 设置供应商选项
func (p *Provider) SetOptions(opts providers.ProviderOptions) error {
	oaiOpts, ok := opts.(*Options)
	if !ok {
		return fmt.Errorf("unknown options type: %T, expected be: %T", opts, &Options{})
	}
	p.opts = *oaiOpts
	return nil
}

// NewRequestOptions 创建一个请求选项
func (*Provider) NewRequestOptions() providers.RequestOptions {
	return NewRequestOptions()
}

// NewRequestBuilder 创建请求构造器
func (p *Provider) NewRequestBuilder() providers.RequestBuilder {
	return NewRequestBuilder(p.opts.ReasoningContentField)
}

// NewDecoder 创建解码器
func (p *Provider) NewDecoder(r io.Reader, stream bool) providers.Decoder {
	if stream {
		return NewChatCompletionChunkDecoder(r, p.opts.ReasoningContentField)
	}
	return &ChatCompletionResponseDecoder{
		Reader:                r,
		ReasoningContentField: p.opts.ReasoningContentField,
	}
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
			Writer:                w,
			ShowReasoningContent:  showReasoningContent,
			ReasoningContentField: p.opts.ReasoningContentField,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported output format: %s", format)
	}
}
