package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/mattn/go-shellwords"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/yhlooo/cllm/pkg/drivers"
	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// NewCallLLMOptions 创建基于默认值的调用 LLM 子命令选项
func NewCallLLMOptions(p providers.Provider) CallLLMOptions {
	return CallLLMOptions{
		ProviderOptions: p.NewOptions(),
		CallLLMOptions: drivers.CallLLMOptions{
			BaseURL:              p.DefaultBaseURL(),
			Extra:                p.NewRequestOptions(),
			ShowReasoningContent: true,
			OutputFormat:         string(providers.FormatHumanReadable),
		},
	}
}

// CallLLMOptions 调用 LLM 子命令选项
type CallLLMOptions struct {
	providers.ProviderOptions
	drivers.CallLLMOptions
	drivers.CallLLMInput

	SessionFile string
	MCPServers  []string
}

// AddFlags 绑定选项到命令行 flags
func (opts *CallLLMOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVarP(&opts.URL, "url", "u", opts.URL, "Request URL")
	fs.StringVarP(&opts.BaseURL, "base-url", "b", opts.BaseURL, "Request base URL")
	fs.StringVarP(&opts.APIKey, "api-key", "k", opts.APIKey, "API Key")
	fs.StringVarP(&opts.Model, "model", "m", opts.Model, "Model name")
	fs.BoolVarP(&opts.Stream, "stream", "s", opts.Stream, "Stream output")
	fs.StringVar(&opts.SessionFile, "session-file", opts.SessionFile, "Session file")
	fs.StringSliceVarP(&opts.Headers, "header", "H", opts.Headers, "Custom header(s)")
	fs.StringSliceVar(&opts.MCPServers, "mcp", opts.MCPServers, `MCP server(s)
  - STDIO: '<name>:[ENV_KEY=VALUE]... <command> [args]...' (e.g. 'example:ENV=VALUE example arg1 arg2')
  - Streamable HTTP: '<name>:<url>' (e.g. 'example:https://example.com/mcp')
`)

	fs.StringVar(&opts.SystemPrompt, "system-prompt", opts.SystemPrompt, "System prompt")
	fs.StringSliceVarP(&opts.Attachments, "attachment", "a", opts.Attachments, "Attachment(s)")

	fs.BoolVar(&opts.ShowReasoningContent, "show-reasoning", opts.ShowReasoningContent, "Show reasoning content")
	fs.BoolVar(&opts.DryRun, "dry-run", opts.DryRun, "No request sent")
	fs.StringVarP(&opts.OutputFormat, "output-format", "o", opts.OutputFormat, "Output format. One of (human-readable, json, raw)")

	opts.ProviderOptions.AddFlags(fs)
	opts.Extra.AddFlags(fs)
}

// newCallLLMCommand 创建指定供应商调用 LLM 的子命令
func newCallLLMCommand(p providers.Provider, desc string) *cobra.Command {
	opts := NewCallLLMOptions(p)

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("%s [PROMPT...]", strings.ToLower(p.Name())),
		Short: desc,
		Long: desc + `

## Input Messages

  ┌────────────────────────────┐
  │     [History Messages]     │
  │     --session-file ...     │
  ├────────────────────────────┤
  │      [System Message]      │
  │    --system-prompt ...     │
  ├────────────────────────────┤
  │       [User Message]       │
  │  --attachment ...  (blob)  │
  │            ...             │
  │       args...  (text)      │
  └────────────────────────────┘
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			globalOpts := GlobalOptionsFromContext(ctx)

			// 设置供应商选项
			if err := p.SetOptions(opts.ProviderOptions); err != nil {
				return fmt.Errorf("set provider %q options error: %w", p.Name(), err)
			}

			// 打开会话存储
			sessionStore := llm.SessionStore(llm.DiscardSessionStore{})
			if opts.SessionFile != "" {
				sessionStore = &llm.FileSessionStore{Path: opts.SessionFile}
			}
			defer func() { _ = sessionStore.Close() }()

			opts.UserPrompts = args

			driver := drivers.DefaultDriver{
				Provider:     p,
				SessionStore: sessionStore,
				Output:       os.Stdout,
				DebugOutput:  os.Stderr,
				Verbose:      globalOpts.Verbose,
			}
			defer func() { _ = driver.CloseMCPConnections() }()

			// 连接 MCP 服务
			for _, mcpServer := range opts.MCPServers {
				connOpts, err := parseMCPServer(mcpServer)
				if err != nil {
					return fmt.Errorf("parse mcp server %q error: %w", mcpServer, err)
				}
				if err := driver.ConnectMCPServer(ctx, *connOpts); err != nil {
					return fmt.Errorf("connect mcp server %q error: %w", mcpServer, err)
				}
			}

			// 调用
			return driver.ReAct(ctx, opts.CallLLMInput, opts.CallLLMOptions)
		},
	}

	opts.AddFlags(cmd.Flags())

	return cmd
}

// parseMCPServer 解析 MCP 服务
func parseMCPServer(mcpServer string) (*drivers.MCPConnectOptions, error) {
	divided := strings.SplitN(mcpServer, ":", 2)
	if len(divided) != 2 {
		return nil, fmt.Errorf("invalid mcp server %q, must begin with '<name>:'", mcpServer)
	}

	name := divided[0]

	if strings.HasPrefix(divided[1], "http://") || strings.HasPrefix(divided[1], "https://") {
		return &drivers.MCPConnectOptions{
			Name: name,
			Type: drivers.HTTPMCPServer,
			URL:  divided[1],
		}, nil
	}

	envs, args, err := shellwords.ParseWithEnvs(divided[1])
	if err != nil {
		return nil, fmt.Errorf("parse mcp server command error: %w", err)
	}

	return &drivers.MCPConnectOptions{
		Name:    name,
		Type:    drivers.StdioMCPServer,
		Command: args,
		Env:     envs,
	}, nil
}
