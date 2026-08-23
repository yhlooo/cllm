package providers

import (
	"context"
	"io"
	"net/http"

	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/llm"
)

// Provider 模型 API 供应商
type Provider interface {
	// Name 返回供应商名
	Name() string
	// DefaultBaseURL 默认请求 URL 前缀
	DefaultBaseURL() string
	// NewOptions 创建供应商选项
	NewOptions() ProviderOptions
	// SetOptions 设置供应商选项
	SetOptions(opts ProviderOptions) error
	// NewRequestOptions 创建一个请求选项
	NewRequestOptions() RequestOptions
	// NewRequestBuilder 创建请求构造器
	NewRequestBuilder() RequestBuilder
	// NewDecoder 创建解码器
	NewDecoder(r io.Reader, stream bool) Decoder
	// NewFormatter 创建格式化器
	NewFormatter(w io.Writer, format OutputFormat, showReasoningContent bool) (Formatter, error)
}

// ProviderOptions 供应商特有的选项
type ProviderOptions interface {
	// AddFlags 绑定选项到命令行 flags
	AddFlags(fs *pflag.FlagSet)
}

// RequestOptions 供应商特有请求选项
type RequestOptions interface {
	// AddFlags 绑定选项到命令行 flags
	AddFlags(fs *pflag.FlagSet)
}

// RequestBuilder 请求构造器
type RequestBuilder interface {
	// WithContext 带上上下文
	WithContext(ctx context.Context) RequestBuilder
	// WithURL 带上完整请求 URL
	WithURL(url string) RequestBuilder
	// WithBaseURL 带上 URL 前缀
	WithBaseURL(baseURL string) RequestBuilder
	// WithAPIKey 带上认证 API Key
	WithAPIKey(apiKey string) RequestBuilder
	// WithHeader 带上请求头
	WithHeader(key, value string) RequestBuilder
	// WithModel 带上模型名
	WithModel(model string) RequestBuilder
	// WithTools 带上可用工具
	WithTools(tools []llm.ToolDesc) RequestBuilder
	// WithStream 带上指定流式模式开关
	WithStream(enabled bool) RequestBuilder
	// WithOptions 带上指定请求选项
	WithOptions(opts RequestOptions) RequestBuilder

	// WithMessages 带上消息
	WithMessages(messages ...llm.Message) RequestBuilder

	// BuildBody 构建请求体内容
	BuildBody() (any, error)
	// Build 构建请求
	Build() (*http.Request, error)
}

// Decoder 解码器
type Decoder interface {
	// Next 解析获取下一个消息
	//
	// 没有下一个消息时返回 io.EOF
	Next() (Message, error)
}

// OutputFormat 输出格式
type OutputFormat string

const (
	FormatHumanReadable OutputFormat = "human-readable"
	FormatJSON          OutputFormat = "json"
	FormatRaw           OutputFormat = "raw"
)

// Formatter 格式化器
type Formatter interface {
	// Format 格式化并输出消息
	Format(msg Message) error
}

// Message 消息
type Message interface {
	// MessageContent 返回对应的对话消息
	MessageContent() []llm.MessageContentPart
	// Raw 返回原始内容
	Raw() []byte
}

// RetryableMessage 可重试的消息
//
// 部分供应商会以特殊的结束原因表示响应异常（例如 Gemini 的
// MALFORMED_FUNCTION_CALL 表示模型侧的函数调用输出异常），
// 实现该接口的消息可以让上层识别并重试请求。
type RetryableMessage interface {
	Message
	// RetryableReason 返回可重试的原因；ok 为 false 表示不可重试
	RetryableReason() (reason string, ok bool)
}

// RetryableError 标记请求可重试的错误
type RetryableError struct {
	Reason string
}

// Error 实现 error 接口
func (e RetryableError) Error() string {
	return e.Reason
}

// RetryableErrorFrom 判断消息是否标记了可重试的原因，若是则返回可重试错误
func RetryableErrorFrom(msg Message) error {
	if retryable, ok := msg.(RetryableMessage); ok {
		if reason, ok := retryable.RetryableReason(); ok {
			return RetryableError{Reason: reason}
		}
	}
	return nil
}
