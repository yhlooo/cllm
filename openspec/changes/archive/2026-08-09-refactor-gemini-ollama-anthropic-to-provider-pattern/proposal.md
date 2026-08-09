## 为什么

当前项目存在两套并行的架构模式：OpenAI 已重构为 provider + driver 分离架构（`pkg/providers/openai/` + `pkg/drivers/`），而 Gemini、Ollama、Anthropic 仍使用旧的紧耦合命令模式（`pkg/llm/` 下各自独立的 request builder、response handler、formatter，配合 `pkg/commands/` 下各自 200+ 行的 RunE 函数）。这导致大量重复代码（session 管理、HTTP 发送、错误处理等逻辑在四个 command 文件中各写一遍），架构不一致，新增 provider 成本高。

## 变更内容

- 为 Gemini、Ollama、Anthropic 各创建 `pkg/providers/<name>/` 包，实现 `providers.Provider` 接口及配套组件（RequestBuilder、Decoder、Message、Formatter、RequestOptions）
- 将 `pkg/ollama/types.go` 整体迁移到 `pkg/providers/ollama/` 内
- 将各 provider 的业务逻辑从 `pkg/llm/req_<name>.go` 迁移到对应的 `pkg/providers/<name>/request_builder.go`（消息格式转换、HTTP 请求构建）
- 将各 provider 的响应解析逻辑从 `pkg/llm/resp_handler_<name>.go` 迁移到 `pkg/providers/<name>/decoder.go` + `messages.go`
- 将各 provider 的格式化输出逻辑从 `pkg/llm/format_<name>.go` 迁移到 `pkg/providers/<name>/formatters.go`
- 将各 provider 的 CLI 参数定义从 `pkg/commands/<name>.go` 迁移到 `pkg/providers/<name>/request_options.go`
- 在 `pkg/commands/root.go` 中将 `newGeminiCommand()`、`newOllamaCommand()`、`newAnthropicCommand()` 替换为通用的 `newCallLLMCommand(&<name>.Provider{}, desc)`
- 原有代码（`pkg/llm/req_*.go`、`pkg/llm/format_*.go`、`pkg/llm/resp_handler_*.go`、`pkg/commands/<name>.go`、`pkg/commands/openai.go`）暂时保留不删除，只是不再被调用

## 能力

### 新增能力

（无——此变更为纯架构重构，不引入新的用户可见功能）

### 修改的能力

（无——现有 spec 级别行为不变。`gemini-generate-content`、`ollama-chat`、`anthropic-create-message` 的命令行接口、输出格式、会话持久化等行为保持一致）

## 影响

- **新增文件**：`pkg/providers/gemini/`（6 个文件）、`pkg/providers/ollama/`（6 个文件 + 迁移 types.go）、`pkg/providers/anthropic/`（6 个文件）
- **修改文件**：`pkg/commands/root.go`（替换三个子命令注册方式）
- **删除文件**：`pkg/ollama/types.go`（迁移到 `pkg/providers/ollama/` 内）
- **不再调用但暂保留**：`pkg/llm/req_gemini.go`、`pkg/llm/req_ollama.go`、`pkg/llm/req_anthropic.go`、`pkg/llm/format_gemini.go`、`pkg/llm/format_ollama.go`、`pkg/llm/format_anthropic.go`、`pkg/llm/resp_handler_gemini.go`、`pkg/llm/resp_handler_ollama.go`、`pkg/llm/resp_handler_anthropic.go`、`pkg/commands/gemini.go`、`pkg/commands/ollama.go`、`pkg/commands/anthropic.go`、`pkg/commands/openai.go`、`pkg/llm/request_builders.go`、`pkg/llm/response_handlers.go`、`pkg/llm/formatters.go`
- **依赖无变化**：各 provider 已有的 SDK 依赖（`google.golang.org/genai`、`github.com/anthropics/anthropic-sdk-go`）继续使用，无需新增
- **不受影响**：`pkg/providers/openai/`、`pkg/drivers/`、`pkg/llm/messages.go`、`pkg/llm/session_stores.go`
