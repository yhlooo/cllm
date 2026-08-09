## 1. Gemini Provider 实现

- [x] 1.1 创建 `pkg/providers/gemini/` 包，实现 `provider.go`（Provider 结构体、工厂方法、常量定义）
- [x] 1.2 实现 `request_options.go`（RequestOptions 结构体，包含 Temperature、TopP、TopK、MaxOutputTokens、Stop、Seed、FrequencyPenalty、PresencePenalty、ResponseMIMEType、CandidateCount、Thinking、ThinkingBudget 等字段 + CLI flags 绑定）
- [x] 1.3 实现 `request_builder.go`（RequestBuilder 结构体，实现 llm.Message → Gemini API 格式转换，包括 system 消息分离到 systemInstruction、角色映射 user→"user"/assistant→"model"、连续同角色合并、URL 模板 `/models/{model}:generateContent`、认证 x-goog-api-key header、stream 通过 `?alt=sse` query param）
- [x] 1.4 实现 `decoder.go`（一元响应 Decoder 解析 genai.GenerateContentResponse JSON；流式 Decoder 解析 SSE data: 行格式）
- [x] 1.5 实现 `messages.go`（Message 类型包装 genai.GenerateContentResponse，实现 MessageContent() 提取 text/thought/refusal parts）
- [x] 1.6 实现 `formatters.go`（HumanReadableFormatter，支持思考内容暗色显示、流式和非流式两种模式）

## 2. Ollama Provider 实现

- [x] 2.1 将 `pkg/ollama/types.go` 迁移到 `pkg/providers/ollama/` 包内（保留原有类型定义如 ChatRequest、ChatResponse、ChatMessage、Options 等）
- [x] 2.2 创建 `pkg/providers/ollama/` 包，实现 `provider.go`（Provider 结构体、工厂方法、常量定义）
- [x] 2.3 实现 `request_options.go`（RequestOptions 结构体，包含 Format、KeepAlive、Think、Logprobs、TopLogprobs 及 Options 子结构字段 Temperature、TopP、TopK、NumPredict、Stop、Seed + CLI flags 绑定） 
- [x] 2.4 实现 `request_builder.go`（RequestBuilder 结构体，实现 llm.Message → Ollama Chat API 格式转换，包括 system/user/assistant 角色映射、图片提取到独立 Images 数组、Options 子结构体嵌套组装、认证 Bearer token header）
- [x] 2.5 实现 `decoder.go`（一元响应 Decoder 解析 ChatResponse JSON；流式 Decoder 解析 NDJSON 行格式，accumulate 直到 `done: true`）
- [x] 2.6 实现 `messages.go`（Message 类型包装 ChatResponse，实现 MessageContent() 提取 text/thinking 内容）
- [x] 2.7 实现 `formatters.go`（HumanReadableFormatter，支持思考内容暗色显示、流式 ANSI 状态管理）

## 3. Anthropic Provider 实现

- [x] 3.1 创建 `pkg/providers/anthropic/` 包，实现 `provider.go`（Provider 结构体、工厂方法、常量定义）
- [x] 3.2 实现 `request_options.go`（RequestOptions 结构体，包含 AnthropicVersion [默认 "2023-06-01"]、AnthropicBeta、MaxTokens [默认 4096]、Temperature、TopP、TopK、Stop、Thinking、ThinkingBudget + CLI flags 绑定）
- [x] 3.3 实现 `request_builder.go`（RequestBuilder 结构体，实现 llm.Message → Anthropic Messages API 格式转换，包括 system 消息分离到顶层 system 字段、text/image blob 内容块转换、x-api-key 认证、anthropic-version header、stream 注入 JSON body）
- [x] 3.4 实现 `decoder.go`（一元响应 Decoder 解析 anthropic.Message JSON；流式 Decoder 解析 SSE event/data 事件格式）
- [x] 3.5 实现 `messages.go`（Message 类型包装 anthropic.Message，实现 MessageContent() 提取 text/thinking/refusal content blocks）
- [x] 3.6 实现 `formatters.go`（HumanReadableFormatter，支持 thinking block 暗色显示、流式和非流式两种模式、finish reason 输出）

## 4. CLI 命令切换

- [x] 4.1 在 `pkg/commands/root.go` 中将 `newGeminiCommand()` 替换为 `newCallLLMCommand(&gemini.Provider{}, desc)`
- [x] 4.2 在 `pkg/commands/root.go` 中将 `newOllamaCommand()` 替换为 `newCallLLMCommand(&ollama.Provider{}, desc)`
- [x] 4.3 在 `pkg/commands/root.go` 中将 `newAnthropicCommand()` 替换为 `newCallLLMCommand(&anthropic.Provider{}, desc)`
- [x] 4.4 更新 `pkg/commands/root.go` 的 import，移除旧 provider 命令包引用，添加新 provider 包引用

## 5. 代码质量检查

- [x] 5.1 运行 `go fmt ./...` 格式化代码
- [x] 5.2 运行 `go vet ./...` 静态检查
- [x] 5.3 运行 `go test ./...` 单元测试
- [x] 5.4 确认旧的 `pkg/ollama/` import 路径已清理（如 `pkg/commands/ollama.go` 中的引用不再需要）
