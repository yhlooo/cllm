package drivers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// DefaultDriver 默认驱动器
type DefaultDriver struct {
	// 模型 API 供应商
	Provider providers.Provider
	// 会话存储器
	SessionStore llm.SessionStore
	// 结果输出
	Output io.Writer
	// 调试信息输出
	DebugOutput io.Writer
	// 是否打印更多日志
	Verbose bool
}

// CallLLMOptions 请求 LLM 选项
type CallLLMOptions struct {
	// 完整请求 URL
	URL string
	// 请求 URL 前缀
	BaseURL string
	// API 密钥
	APIKey string
	// 额外请求头
	Headers []string
	// 模型
	Model string
	// 是否开启流式模式
	Stream bool

	// 系统提示词
	SystemPrompt string
	// 附件
	Attachments []string
	// 用户提示词
	UserPrompts []string

	// 其它供应商专有请求选项
	Extra providers.RequestOptions

	// 是否展示思考过程
	ShowReasoningContent bool
	// 输出格式
	OutputFormat string
	// 是否仅打印请求而不实际发送请求
	DryRun bool
}

// CallLLM 请求 LLM
func (d *DefaultDriver) CallLLM(ctx context.Context, opts CallLLMOptions) error {
	// 创建请求构造器
	builder := d.Provider.NewRequestBuilder().
		WithContext(ctx).
		WithBaseURL(opts.BaseURL).
		WithURL(opts.URL).
		WithAPIKey(opts.APIKey).
		WithModel(opts.Model).
		WithStream(opts.Stream).
		WithOptions(opts.Extra)

	// 添加请求头
	for _, h := range opts.Headers {
		key, value, err := parseHeader(h)
		if err != nil {
			return fmt.Errorf("invalid header %q: %w (must be in format 'Key: value')", h, err)
		}
		builder = builder.WithHeader(key, value)
	}

	// 加载历史消息
	history, err := d.SessionStore.Load()
	if err != nil {
		return fmt.Errorf("load session history error: %w", err)
	}
	builder = builder.WithMessages(history...)

	// 添加系统消息
	if opts.SystemPrompt != "" {
		spMsg := llm.SystemMessage(llm.TextPart(opts.SystemPrompt))
		builder = builder.WithMessages(spMsg)
		if err := d.SessionStore.Add(spMsg); err != nil {
			return fmt.Errorf("store system message error: %w", err)
		}
	}

	// 组装用户消息
	var userParts []llm.MessageContentPart
	for _, path := range opts.Attachments {
		p, err := llm.ReadBlobFile(path)
		if err != nil {
			return fmt.Errorf("read attachment %q error: %w", path, err)
		}
		userParts = append(userParts, p)
	}
	for _, prompt := range opts.UserPrompts {
		attachmentParts, err := llm.ParseTextAttachments(prompt)
		if err != nil {
			return err
		}
		userParts = append(userParts, attachmentParts...)
		userParts = append(userParts, llm.TextPart(prompt))
	}
	if len(userParts) > 0 {
		usrMsg := llm.UserMessage(userParts...)
		builder = builder.WithMessages(usrMsg)
		if err := d.SessionStore.Add(usrMsg); err != nil {
			return fmt.Errorf("store user message error: %w", err)
		}
	}

	// 构建请求
	req, err := builder.Build()
	if err != nil {
		return fmt.Errorf("build request error: %w", err)
	}
	if d.Verbose {
		var reqBody any
		if !opts.DryRun {
			reqBody, _ = builder.BuildBody()
		}
		printRequest(d.DebugOutput, req, reqBody)
	}

	if opts.DryRun {
		reqBody, _ := builder.BuildBody()
		reqBodyRaw, _ := json.MarshalIndent(reqBody, "", "  ")
		_, err = fmt.Fprintln(d.Output, string(reqBodyRaw))
		return err
	}

	// 发送请求
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("send request error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if d.Verbose {
		printResponse(d.DebugOutput, resp)
	}

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(d.Output, resp.Body)
		return fmt.Errorf("unexpected status code: %d (!= 200)", resp.StatusCode)
	}

	// 输出结果
	formatter, err := d.Provider.NewFormatter(
		d.Output,
		providers.OutputFormat(opts.OutputFormat),
		opts.ShowReasoningContent,
	)
	if err != nil {
		return fmt.Errorf("new formatter error: %w", err)
	}
	if opts.Stream {
		err = d.handleStreamResponse(resp, formatter)
	} else {
		err = d.handleUnaryResponse(resp, formatter)
	}
	if err != nil {
		return fmt.Errorf("read from response error: %w", err)
	}

	return nil
}

// handleUnaryResponse 处理一元响应
func (d *DefaultDriver) handleUnaryResponse(resp *http.Response, formatter providers.Formatter) error {
	// 解析响应
	decoder := d.Provider.NewDecoder(resp.Body, false)
	data, err := decoder.Next()
	if err != nil {
		return fmt.Errorf("decode response error: %w", err)
	}

	// 格式化输出
	if err := formatter.Format(data); err != nil {
		return fmt.Errorf("format output data error: %w, content: %s", err, string(data.Raw()))
	}

	// 记录历史
	if err := d.SessionStore.Add(llm.AssistantMessage(data.MessageContent()...)); err != nil {
		return fmt.Errorf("store assistant message error: %w", err)
	}

	return nil
}

// handleStreamResponse 处理流式响应
func (d *DefaultDriver) handleStreamResponse(resp *http.Response, formatter providers.Formatter) error {
	decoder := d.Provider.NewDecoder(resp.Body, true)

	var parts []llm.MessageContentPart
	for {
		// 解析流式输出
		data, err := decoder.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("decode chunk error: %w", err)
		}

		// 格式化输出
		if err := formatter.Format(data); err != nil {
			return fmt.Errorf("format output data error: %w, content: %s", err, string(data.Raw()))
		}

		parts = append(parts, data.MessageContent()...)
	}

	// 记录历史
	if err := d.SessionStore.Add(llm.AssistantMessage(parts...)); err != nil {
		return fmt.Errorf("store assistant message error: %w", err)
	}

	return nil
}

// printRequest 打印请求
func printRequest(w io.Writer, req *http.Request, reqBody any) {
	// 请求行
	_, _ = w.Write([]byte(fmt.Sprintf("> %s %s %s\n", req.Method, req.URL.RequestURI(), req.Proto)))

	// 请求头
	_, _ = w.Write([]byte(fmt.Sprintf("> Host: %s\n", req.Host)))
	headerKeys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)
	for _, k := range headerKeys {
		for _, v := range req.Header[k] {
			_, _ = w.Write([]byte(fmt.Sprintf("> %s: %s\n", k, v)))
		}
	}
	_, _ = w.Write([]byte(fmt.Sprintf("> Content-Length: %d\n", req.ContentLength)))
	_, _ = w.Write([]byte(">\n"))

	if reqBody != nil {
		reqBodyRaw, _ := json.MarshalIndent(reqBody, "> ", "  ")
		_, _ = w.Write([]byte("> " + string(reqBodyRaw) + "\n"))
	}
}

// printResponse 打印响应
func printResponse(w io.Writer, resp *http.Response) {
	_, _ = w.Write([]byte(fmt.Sprintf("< %s %s\n", resp.Proto, resp.Status)))

	// 响应头
	headerKeys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)
	sort.Strings(headerKeys)
	for _, k := range headerKeys {
		for _, v := range resp.Header[k] {
			_, _ = w.Write([]byte(fmt.Sprintf("< %s: %s\n", k, v)))
		}
	}
	_, _ = w.Write([]byte("<\n"))
}

// parseHeader 解析请求头
func parseHeader(content string) (key, value string, err error) {
	divided := strings.SplitN(content, ":", 2)
	if len(divided) != 2 {
		return "", "", fmt.Errorf("missing ':'")
	}

	key = strings.TrimSpace(divided[0])
	if key == "" {
		return "", "", fmt.Errorf("missing key")
	}
	value = strings.TrimSpace(divided[1])

	return key, value, nil
}
