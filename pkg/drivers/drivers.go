package drivers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/go-logr/logr"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/yhlooo/cllm/pkg/llm"
	cllmmcp "github.com/yhlooo/cllm/pkg/mcp"
	"github.com/yhlooo/cllm/pkg/providers"
	"github.com/yhlooo/cllm/pkg/version"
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
	// Re-Act 循环中最大 LLM 调用轮次， 0 表示不限制
	MaxTurn int
	// 单轮 LLM 请求的最大尝试次数（含首次请求，供应商标记响应可重试时生效），0 表示使用默认值
	MaxCallAttempts int

	tools       []llm.ToolDesc
	toolMap     map[string]llm.Tool
	mcpSessions []*mcp.ClientSession
}

// MCPConnectOptions MCP 连接选项
type MCPConnectOptions struct {
	Name string        `json:"name"`
	Type MCPServerType `json:"type,omitempty"`

	Command []string `json:"command,omitempty"`
	Env     []string `json:"env,omitempty"`

	URL string `json:"url,omitempty"`
}

// MCPServerType MCP 服务传输类型
type MCPServerType string

const (
	StdioMCPServer MCPServerType = "stdio"
	HTTPMCPServer  MCPServerType = "http"
)

// defaultMaxCallAttempts 单轮 LLM 请求的默认最大尝试次数
const defaultMaxCallAttempts = 3

// ConnectMCPServer 连接 MCP 服务
func (d *DefaultDriver) ConnectMCPServer(ctx context.Context, opts MCPConnectOptions) error {
	client := mcp.NewClient(&mcp.Implementation{Name: "cllm", Version: version.Version}, nil)

	var transport mcp.Transport
	switch opts.Type {
	case HTTPMCPServer:
		transport = &mcp.StreamableClientTransport{
			Endpoint: opts.URL,
		}
		// TODO: OAuth Handler
	case StdioMCPServer:
		cmd := exec.Command(opts.Command[0], opts.Command[1:]...)
		cmd.Env = append(os.Environ(), opts.Env...)
		transport = &mcp.CommandTransport{Command: cmd}

	default:
		return fmt.Errorf("unsupported mcp server type: %q", opts.Type)
	}

	sess, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return fmt.Errorf("connect mcp server %q error: %w", opts.Name, err)
	}
	d.mcpSessions = append(d.mcpSessions, sess)

	tools, err := cllmmcp.LoadTools(ctx, sess)
	if err != nil {
		return fmt.Errorf("load tools from mcp server %q error: %w", opts.Name, err)
	}

	for _, tool := range tools {
		toolDesc := tool.Desc()
		toolDesc.Name = fmt.Sprintf("mcp__%s__%s", opts.Name, toolDesc.Name)
		// 记录工具
		d.tools = append(d.tools, toolDesc)
		if d.toolMap == nil {
			d.toolMap = make(map[string]llm.Tool)
		}
		d.toolMap[toolDesc.Name] = tool
	}

	return nil
}

// CloseMCPConnections 关闭 MCP 连接
func (d *DefaultDriver) CloseMCPConnections() error {
	var errs []error
	for _, sess := range d.mcpSessions {
		if err := sess.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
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

	// 其它供应商专有请求选项
	Extra providers.RequestOptions

	// 是否展示思考过程
	ShowReasoningContent bool
	// 输出格式
	OutputFormat string
	// 是否仅打印请求而不实际发送请求
	DryRun bool
}

// CallLLMInput 调用 LLM 输入
type CallLLMInput struct {
	// 系统提示词
	SystemPrompt string
	// 附件
	Attachments []string
	// 用户提示词
	UserPrompts []string
}

// ReAct 推理 -> 行动 -> 推理 -> .. 循环
func (d *DefaultDriver) ReAct(ctx context.Context, in CallLLMInput, opts CallLLMOptions) error {
	// 加载历史消息
	history, err := d.SessionStore.Load()
	if err != nil {
		return fmt.Errorf("load session history error: %w", err)
	}

	var messages []llm.Message

	// 添加系统消息
	if in.SystemPrompt != "" {
		messages = append(messages, llm.SystemMessage(llm.TextPart(in.SystemPrompt)))
	}

	// 组装用户消息
	var userParts []llm.MessageContentPart
	for _, path := range in.Attachments {
		p, err := llm.ReadBlobFile(path)
		if err != nil {
			return fmt.Errorf("read attachment %q error: %w", path, err)
		}
		userParts = append(userParts, p)
	}
	for _, prompt := range in.UserPrompts {
		attachmentParts, err := llm.ParseTextAttachments(prompt)
		if err != nil {
			return err
		}
		userParts = append(userParts, attachmentParts...)
		userParts = append(userParts, llm.TextPart(prompt))
	}
	if len(userParts) > 0 {
		messages = append(messages, llm.UserMessage(userParts...))
	}

	turn := 0
	for {
		turn++
		outMsg, err := d.CallLLM(ctx, history, messages, opts)
		if err != nil {
			return fmt.Errorf("call llm turn %d error: %w", turn, err)
		}
		if outMsg == nil || len(d.tools) == 0 {
			break
		}

		history = append(history, messages...)
		history = append(history, *outMsg)
		messages = nil

		// 获取工具调用请求
		var toolCalls []*llm.MessageContentToolCallPart
		for _, c := range outMsg.Content {
			if c.IsToolCall() {
				toolCalls = append(toolCalls, c.ToolCall)
			}
		}

		if len(toolCalls) == 0 {
			break
		}

		if d.MaxTurn > 0 && turn >= d.MaxTurn {
			return fmt.Errorf("max turn exceeded: %d", turn)
		}

		// 工具调用
		for _, call := range toolCalls {
			tool, ok := d.toolMap[call.Name]
			if !ok {
				// TODO: 通过 formatter 输出错误信息
				messages = append(messages, llm.ToolCallErrorMessage(
					call.ID,
					fmt.Errorf("tool %q not found", call.Name),
				))
				continue
			}

			ret, err := tool.Call(ctx, call.Arguments)
			if err != nil {
				// TODO: 通过 formatter 输出错误信息
				messages = append(messages, llm.ToolCallErrorMessage(
					call.ID,
					fmt.Errorf("call tool %q error: %w", call.Name, err),
				))
				continue
			}

			// TODO: 通过 formatter 输出结果
			messages = append(messages, llm.ToolCallResultMessage(call.ID, ret))
		}
	}

	return nil
}

// CallLLM 请求 LLM
func (d *DefaultDriver) CallLLM(
	ctx context.Context,
	history, messages []llm.Message,
	opts CallLLMOptions,
) (*llm.Message, error) {
	logger := logr.FromContextOrDiscard(ctx)

	// 单轮请求的最大尝试次数
	maxAttempts := d.MaxCallAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxCallAttempts
	}

	var outMsg *llm.Message
	for attempt := 1; ; attempt++ {
		// 创建请求构造器
		builder := d.Provider.NewRequestBuilder().
			WithContext(ctx).
			WithBaseURL(opts.BaseURL).
			WithURL(opts.URL).
			WithAPIKey(opts.APIKey).
			WithModel(opts.Model).
			WithStream(opts.Stream).
			WithTools(d.tools).
			WithOptions(opts.Extra).
			WithMessages(history...).
			WithMessages(messages...)

		// 添加请求头
		for _, h := range opts.Headers {
			key, value, err := parseHeader(h)
			if err != nil {
				return nil, fmt.Errorf("invalid header %q: %w (must be in format 'Key: value')", h, err)
			}
			builder = builder.WithHeader(key, value)
		}

		// 构建请求
		req, err := builder.Build()
		if err != nil {
			return nil, fmt.Errorf("build request error: %w", err)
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
			return nil, err
		}

		// 记录输入消息（请求构建成功后、发送前记录；重试时消息相同，仅首次记录）
		if attempt == 1 {
			for _, msg := range messages {
				if err := d.SessionStore.Add(msg); err != nil {
					return nil, fmt.Errorf("store input message error: %w", err)
				}
			}
		}

		// 发送请求
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("send request error: %w", err)
		}
		if d.Verbose {
			printResponse(d.DebugOutput, resp)
		}

		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(d.Output, resp.Body)
			_ = resp.Body.Close()
			return nil, fmt.Errorf("unexpected status code: %d (!= 200)", resp.StatusCode)
		}

		// 输出结果
		formatter, err := d.Provider.NewFormatter(
			d.Output,
			providers.OutputFormat(opts.OutputFormat),
			opts.ShowReasoningContent,
		)
		if err != nil {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("new formatter error: %w", err)
		}

		if opts.Stream {
			outMsg, err = d.handleStreamResponse(resp, formatter)
		} else {
			outMsg, err = d.handleUnaryResponse(resp, formatter)
		}
		_ = resp.Body.Close()

		if err == nil {
			break
		}

		// 供应商标记了可重试的响应异常（如 Gemini 的 MALFORMED_FUNCTION_CALL），
		// 在重试次数上限内重试本轮请求
		var retryableErr providers.RetryableError
		if attempt < maxAttempts && errors.As(err, &retryableErr) {
			logger.Info(
				"retry request due to retryable response error",
				"attempt", attempt,
				"reason", retryableErr.Reason,
			)
			continue
		}

		return outMsg, fmt.Errorf("read from response error: %w", err)
	}

	// 记录输出消息
	if err := d.SessionStore.Add(*outMsg); err != nil {
		return outMsg, fmt.Errorf("store assistant message error: %w", err)
	}

	return outMsg, nil
}

// handleUnaryResponse 处理一元响应
func (d *DefaultDriver) handleUnaryResponse(resp *http.Response, formatter providers.Formatter) (*llm.Message, error) {
	// 解析响应
	decoder := d.Provider.NewDecoder(resp.Body, false)
	data, err := decoder.Next()
	if err != nil {
		return nil, fmt.Errorf("decode response error: %w", err)
	}

	// 供应商标记了可重试的响应异常，跳过输出（由上层重试本轮请求）
	if err := providers.RetryableErrorFrom(data); err != nil {
		return nil, err
	}

	// 格式化输出
	if err := formatter.Format(data); err != nil {
		return nil, fmt.Errorf("format output data error: %w, content: %s", err, string(data.Raw()))
	}

	outMsg := llm.AssistantMessage(data.MessageContent()...)

	return &outMsg, nil
}

// handleStreamResponse 处理流式响应
func (d *DefaultDriver) handleStreamResponse(
	resp *http.Response,
	formatter providers.Formatter,
) (*llm.Message, error) {
	decoder := d.Provider.NewDecoder(resp.Body, true)

	var parts []llm.MessageContentPart
	for {
		// 解析流式输出
		data, err := decoder.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("decode chunk error: %w", err)
		}

		// 供应商标记了可重试的响应异常，跳过输出（由上层重试本轮请求）
		if err := providers.RetryableErrorFrom(data); err != nil {
			return nil, err
		}

		// 格式化输出
		if err := formatter.Format(data); err != nil {
			return nil, fmt.Errorf("format output data error: %w, content: %s", err, string(data.Raw()))
		}

		parts = append(parts, data.MessageContent()...)
	}

	outMsg := llm.AssistantMessage(parts...)

	return &outMsg, nil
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
