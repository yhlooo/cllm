package drivers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// retryableMsg 测试用消息，可标记为可重试
type retryableMsg struct {
	providers.RawOnlyMessage
	text      string
	retryable bool
}

var _ providers.Message = (*retryableMsg)(nil)

// MessageContent 返回对应的对话消息
func (m *retryableMsg) MessageContent() []llm.MessageContentPart {
	if m.text == "" {
		return nil
	}
	return []llm.MessageContentPart{llm.TextPart(m.text)}
}

// RetryableReason 返回可重试的原因
func (m *retryableMsg) RetryableReason() (string, bool) {
	if m.retryable {
		return "test retryable", true
	}
	return "", false
}

// fakeMessageDecoder 测试用解码器，读取 body 后返回一个消息
//
// body 内容为 "retryable" 时标记为可重试，模拟供应商标记的可重试响应。
type fakeMessageDecoder struct {
	reader io.Reader
}

var _ providers.Decoder = (*fakeMessageDecoder)(nil)

// Next 解析获取下一个消息
func (d *fakeMessageDecoder) Next() (providers.Message, error) {
	content, err := io.ReadAll(d.reader)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, io.EOF
	}
	text := string(content)
	return &retryableMsg{
		text:      text,
		retryable: text == "retryable",
	}, nil
}

// fakeSessionStore 测试用会话存储器，记录写入的消息
type fakeSessionStore struct {
	messages []llm.Message
}

var _ llm.SessionStore = (*fakeSessionStore)(nil)

// Load 加载历史消息
func (s *fakeSessionStore) Load() ([]llm.Message, error) {
	return nil, nil
}

// Add 记录指定消息
func (s *fakeSessionStore) Add(msg llm.Message) error {
	s.messages = append(s.messages, msg)
	return nil
}

// Close 关闭
func (*fakeSessionStore) Close() error { return nil }

// fakeRequestBuilder 测试用请求构造器
type fakeRequestBuilder struct {
	url      string
	buildErr error
}

var _ providers.RequestBuilder = (*fakeRequestBuilder)(nil)

// WithContext 带上上下文
func (b *fakeRequestBuilder) WithContext(_ context.Context) providers.RequestBuilder { return b }

// WithURL 带上完整请求 URL
func (b *fakeRequestBuilder) WithURL(url string) providers.RequestBuilder {
	if url != "" {
		b.url = url
	}
	return b
}

// WithBaseURL 带上 URL 前缀
func (b *fakeRequestBuilder) WithBaseURL(_ string) providers.RequestBuilder { return b }

// WithAPIKey 带上认证 API Key
func (b *fakeRequestBuilder) WithAPIKey(_ string) providers.RequestBuilder { return b }

// WithHeader 带上请求头
func (b *fakeRequestBuilder) WithHeader(_, _ string) providers.RequestBuilder { return b }

// WithModel 带上模型名
func (b *fakeRequestBuilder) WithModel(_ string) providers.RequestBuilder { return b }

// WithTools 带上可用工具
func (b *fakeRequestBuilder) WithTools(_ []llm.ToolDesc) providers.RequestBuilder { return b }

// WithStream 带上指定流式模式开关
func (b *fakeRequestBuilder) WithStream(_ bool) providers.RequestBuilder { return b }

// WithOptions 带上指定请求选项
func (b *fakeRequestBuilder) WithOptions(_ providers.RequestOptions) providers.RequestBuilder {
	return b
}

// WithMessages 带上消息
func (b *fakeRequestBuilder) WithMessages(_ ...llm.Message) providers.RequestBuilder { return b }

// BuildBody 构建请求体内容
func (b *fakeRequestBuilder) BuildBody() (any, error) { return nil, nil }

// Build 构建请求
func (b *fakeRequestBuilder) Build() (*http.Request, error) {
	if b.buildErr != nil {
		return nil, b.buildErr
	}
	return http.NewRequest(http.MethodPost, b.url, strings.NewReader(""))
}

// fakeFormatter 测试用格式化器
type fakeFormatter struct {
	output io.Writer
}

var _ providers.Formatter = (*fakeFormatter)(nil)

// Format 格式化并输出消息
func (f *fakeFormatter) Format(msg providers.Message) error {
	for _, part := range msg.MessageContent() {
		if part.IsText() {
			if _, err := f.output.Write([]byte(part.Text.Content)); err != nil {
				return err
			}
		}
	}
	return nil
}

// fakeProvider 测试用供应商
type fakeProvider struct {
	builder providers.RequestBuilder
}

var _ providers.Provider = (*fakeProvider)(nil)

// Name 返回供应商名
func (*fakeProvider) Name() string { return "fake" }

// DefaultBaseURL 默认请求 URL 前缀
func (*fakeProvider) DefaultBaseURL() string { return "http://fake" }

// NewOptions 创建供应商选项
func (*fakeProvider) NewOptions() providers.ProviderOptions { return &fakeProviderOptions{} }

// SetOptions 设置供应商选项
func (*fakeProvider) SetOptions(_ providers.ProviderOptions) error { return nil }

// NewRequestOptions 创建一个请求选项
func (*fakeProvider) NewRequestOptions() providers.RequestOptions { return &fakeRequestOptions{} }

// NewRequestBuilder 创建请求构造器
func (p *fakeProvider) NewRequestBuilder() providers.RequestBuilder {
	if p.builder != nil {
		return p.builder
	}
	return &fakeRequestBuilder{}
}

// NewDecoder 创建解码器
func (*fakeProvider) NewDecoder(r io.Reader, _ bool) providers.Decoder {
	return &fakeMessageDecoder{reader: r}
}

// NewFormatter 创建格式化器
func (*fakeProvider) NewFormatter(
	w io.Writer,
	_ providers.OutputFormat,
	_ bool,
) (providers.Formatter, error) {
	return &fakeFormatter{output: w}, nil
}

// fakeProviderOptions 测试用供应商选项
type fakeProviderOptions struct{}

var _ providers.ProviderOptions = (*fakeProviderOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (*fakeProviderOptions) AddFlags(_ *pflag.FlagSet) {}

// fakeRequestOptions 测试用请求选项
type fakeRequestOptions struct{}

var _ providers.RequestOptions = (*fakeRequestOptions)(nil)

// AddFlags 绑定选项到命令行 flags
func (*fakeRequestOptions) AddFlags(_ *pflag.FlagSet) {}

// newTestDriver 创建测试用驱动器
func newTestDriver(p providers.Provider) (*DefaultDriver, *strings.Builder) {
	output := &strings.Builder{}
	return &DefaultDriver{
		Provider:     p,
		SessionStore: llm.DiscardSessionStore{},
		Output:       output,
		DebugOutput:  io.Discard,
	}, output
}

// TestCallLLMRetryOnRetryableError 测试响应标记可重试时自动重试
func TestCallLLMRetryOnRetryableError(t *testing.T) {
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// 首次请求返回可重试的异常响应，之后返回正常响应
		if requestCount.Add(1) == 1 {
			_, _ = w.Write([]byte("retryable"))
			return
		}
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()

	store := &fakeSessionStore{}
	provider := &fakeProvider{}
	driver, output := newTestDriver(provider)
	driver.SessionStore = store

	outMsg, err := driver.CallLLM(
		context.Background(),
		nil,
		[]llm.Message{llm.UserMessage(llm.TextPart("hi"))},
		CallLLMOptions{URL: server.URL, Extra: &fakeRequestOptions{}},
	)
	if err != nil {
		t.Fatalf("CallLLM error: %v", err)
	}

	if requestCount.Load() != 2 {
		t.Errorf("expect 2 requests (1 retry), got: %d", requestCount.Load())
	}
	if len(outMsg.Content) != 1 || outMsg.Content[0].Text.Content != "hello" {
		t.Errorf("unexpected output message: %+v", outMsg)
	}
	// 输出只包含最终成功的内容
	if output.String() != "hello" {
		t.Errorf("unexpected output: %q", output.String())
	}
	// 输入消息与输出消息各记录一次（重试不重复记录输入消息）
	if len(store.messages) != 2 {
		t.Errorf("expect 2 stored messages (input once + output once), got: %d", len(store.messages))
	}
}

// TestCallLLMBuildErrorNotRecordInput 测试构造请求失败时不记录输入消息
func TestCallLLMBuildErrorNotRecordInput(t *testing.T) {
	store := &fakeSessionStore{}
	provider := &fakeProvider{
		builder: &fakeRequestBuilder{buildErr: errors.New("build failed")},
	}
	driver, _ := newTestDriver(provider)
	driver.SessionStore = store

	_, err := driver.CallLLM(
		context.Background(),
		nil,
		[]llm.Message{llm.UserMessage(llm.TextPart("hi"))},
		CallLLMOptions{URL: "http://fake", Extra: &fakeRequestOptions{}},
	)
	if err == nil {
		t.Fatalf("expect build error")
	}
	if len(store.messages) != 0 {
		t.Errorf("expect no message stored on build error, got: %d", len(store.messages))
	}
}

// TestCallLLMRetryExhausted 测试重试次数用尽后返回错误
func TestCallLLMRetryExhausted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("retryable"))
	}))
	defer server.Close()

	provider := &fakeProvider{}
	driver, _ := newTestDriver(provider)
	// 只允许一次尝试
	driver.MaxCallAttempts = 1

	_, err := driver.CallLLM(
		context.Background(),
		nil,
		[]llm.Message{llm.UserMessage(llm.TextPart("hi"))},
		CallLLMOptions{URL: server.URL, Extra: &fakeRequestOptions{}},
	)
	if err == nil {
		t.Fatalf("expect error when retry attempts exhausted")
	}

	var retryableErr providers.RetryableError
	if !errors.As(err, &retryableErr) {
		t.Errorf("expect retryable error, got: %v", err)
	}
}

// TestCallLLMNoRetryWhenNotRetryable 测试不可重试的响应不重试
func TestCallLLMNoRetryWhenNotRetryable(t *testing.T) {
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()

	provider := &fakeProvider{}
	driver, _ := newTestDriver(provider)

	_, err := driver.CallLLM(
		context.Background(),
		nil,
		[]llm.Message{llm.UserMessage(llm.TextPart("hi"))},
		CallLLMOptions{URL: server.URL, Extra: &fakeRequestOptions{}},
	)
	if err != nil {
		t.Fatalf("CallLLM error: %v", err)
	}
	if requestCount.Load() != 1 {
		t.Errorf("expect 1 request, got: %d", requestCount.Load())
	}
}
