## 上下文

项目在 `dev/refactor-providers` 分支上已完成 OpenAI 的 provider 模式重构（commit `7f884d4`），建立了清晰的 provider + driver 分离架构：

```
pkg/providers/          ← Provider 接口 + 共享组件
  openai/               ← OpenAI Provider 实现（参照模板）
pkg/drivers/            ← DefaultDriver 通用编排层
pkg/commands/call_llm.go ← 通用命令工厂 newCallLLMCommand()
```

Gemini、Ollama、Anthropic 仍使用旧架构（`pkg/llm/req_*.go`、`pkg/llm/resp_handler_*.go`、`pkg/llm/format_*.go`），各自 command 文件中有大量重复的 session 管理、HTTP 发送、错误处理逻辑。

三个旧 provider 均已稳定运行，有对应的 OpenSpec specs（`gemini-generate-content`、`ollama-chat`、`anthropic-create-message`）。本次重构不改变任何 spec 级别的行为。

### 旧架构 vs 新架构对比

```
旧（Gemini/Ollama/Anthropic）              新（OpenAI，目标模式）
──────────────────────────────────────    ──────────────────────────────────
pkg/commands/gemini.go (~295 行)          pkg/commands/call_llm.go (~115 行)
  RunE 中包含:                               RunE 中只有:
  - 创建 builder                              - p.SetOptions(opts)
  - 加载 session                              - 创建 session store
  - 组装消息                                  - driver.CallLLM(ctx, opts)
  - 类型断言设专属参数                              ↓
  - Build → 发请求 → 选 formatter        pkg/drivers/drivers.go
  - 创建 handler → 处理响应                   所有通用逻辑集中在此

pkg/llm/req_gemini.go                    pkg/providers/gemini/request_builder.go
pkg/llm/resp_handler_gemini.go           pkg/providers/gemini/decoder.go + messages.go
pkg/llm/format_gemini.go                 pkg/providers/gemini/formatters.go
pkg/commands/gemini.go 中的 Options      pkg/providers/gemini/request_options.go
```

## 目标 / 非目标

**目标：**

- 为 Gemini、Ollama、Anthropic 各创建 `pkg/providers/<name>/` 包，完整实现 `providers.Provider` 接口
- 每个 provider 包含 6 个文件：`provider.go`、`request_builder.go`、`request_options.go`、`decoder.go`、`messages.go`、`formatters.go`
- 将 `pkg/commands/root.go` 中三个子命令改为使用通用 `newCallLLMCommand()`
- 保持所有 CLI 参数、输出格式、会话行为完全不变
- 旧代码保留但不调用

**非目标：**

- 不删除任何旧代码文件
- 不修改 `providers.Provider` 等核心接口定义
- 不修改 `drivers.DefaultDriver` 的行为
- 不新增或修改 OpenSpec specs
- 不统一各 provider 的 HTTP 请求参数（如 Gemini 的 URL 模板与 OpenAI 不同，保持各自实现）

## 决策

### 决策 1：每个 Provider 的文件结构与 OpenAI 完全对齐

**选择**：每个 provider 包含与 `pkg/providers/openai/` 相同的 6 个文件，职责一一对应。

```
pkg/providers/<name>/
├── provider.go          ← Provider 结构体，工厂方法
├── request_builder.go   ← RequestBuilder 实现，llm.Message → API 格式转换，构建 *http.Request
├── request_options.go   ← RequestOptions 结构体，供应商特有参数 + CLI flags 绑定
├── decoder.go           ← Decoder 实现，一元和流式响应解析
├── messages.go          ← Message 类型，实现 providers.Message 接口（提取 MessageContent）
└── formatters.go        ← HumanReadableFormatter 实现
```

**理由**：与 OpenAI 结构一致，降低认知负担；每个文件职责单一，便于理解和维护。

**替代方案**：合并部分文件（如 decoder + messages 合并）。不采用——OpenAI 已建立清晰的文件边界，跟随即可。

### 决策 2：Gemini 使用 genai SDK 类型（与 OpenAI 使用 openai-go SDK 方式一致）

**选择**：在 `request_builder.go` 和 `messages.go` 中使用 `google.golang.org/genai` 的类型定义（如 `genai.GenerateContentResponse`、`genai.Content`、`genai.Part` 等），HTTP 工作流完全自行实现。

**理由**：
- 与 OpenAI 使用 `github.com/openai/openai-go` 类型的方式一致——SDK 提供类型安全和 JSON 序列化，HTTP 层保留完全控制
- 现有 `pkg/llm/req_gemini.go` 中的自定义 struct（`geminiGenerateContentRequest`）可以直接用 genai 的 `GenerateContentRequest` 替代，减少维护成本
- `genai.ThinkingConfig` 等嵌套类型已处理好序列化，无需手动构造

**注意事项**：genai SDK 的某些类型使用指针和 wrapper，在 `WithOptions` 中设置参数时需注意零值语义。

### 决策 3：Ollama 类型整体迁移到 provider 包内

**选择**：将 `pkg/ollama/types.go` 中的 `ChatRequest`、`ChatResponse`、`ChatMessage`、`Options` 等类型迁移到 `pkg/providers/ollama/` 包内（可以是独立的 `types.go` 或融入各文件），原 `pkg/ollama/` 目录删除。

**理由**：
- Ollama 类型是该 provider 的私有实现细节，不应暴露为独立包
- 迁移后 `pkg/ollama/` 不再有被引用的代码
- 与 OpenAI provider 自包含（无需外部类型包）的方式一致

**替代方案**：在 provider 包中 import 原 `pkg/ollama/`。不采用——这保持了不必要的包分离，且 `pkg/ollama/` 仅被 Ollama provider 使用。

### 决策 4：Anthropic anthropic-version header 放在 RequestOptions

**选择**：`RequestOptions` 中包含 `AnthropicVersion` 字段（默认 `"2023-06-01"`），在 `WithOptions()` 中设置，`Build()` 时作为 header 写入请求。同时提供 `AnthropicBeta` 字段支持可选 beta 功能。

```go
type RequestOptions struct {
    AnthropicVersion string  // 默认 "2023-06-01"
    AnthropicBeta    string  // 可选，如 "tools-2025-06-05"
    MaxTokens        int64   // 默认 4096（Anthropic 必填）
    // ... 其他参数
}
```

**理由**：
- `anthropic-version` 是 API 版本控制参数，语义上属于请求配置而非供应商全局配置
- 放在 `RequestOptions` 中允许每次请求覆盖，与 `--header` 参数的自然交互一致
- 有合理的默认值，一般用户无需关心

### 决策 5：各 Provider 的 RequestBuilder 处理各自 API 的特殊性

每个 provider 的 API 有不同的消息结构约定，这些差异封装在各自的 `RequestBuilder.WithMessages()` 中：

| 特性 | OpenAI | Gemini | Ollama | Anthropic |
|------|--------|--------|--------|-----------|
| System 消息位置 | messages[] | systemInstruction | messages[] | 顶层 system 字段 |
| System 消息格式 | 文本/多 part | 合并为单一 Content | 独立 role 消息 | TextBlock 数组 |
| User role 名称 | `"user"` | `"user"` | `"user"` | `"user"` |
| Assistant role 名称 | `"assistant"` | `"model"` | `"assistant"` | `"assistant"` |
| 图片格式 | base64 data URL | inline_data blob | base64 字符串 | base64 source block |
| 思考内容 | `reasoning_content` 扩展字段 | `part.Thought == true` | `message.Thinking` 字段 | `thinking` content block |
| 角色合并策略 | 不合并 | 连续同角色合并 | 不合并 | 交错 user/assistant |

**理由**：这些是各 API 的本质差异，无法也不应该在 driver 层统一。Provider 接口的 `RequestBuilder` 抽象正是为了封装这些差异。

### 决策 6：Decoder 统一返回 providers.Message，内部包装 SDK 类型

**选择**：每个 provider 的 Decoder 返回自定义 `Message` 类型，该类型包装 SDK 的响应结构体并实现 `providers.Message` 接口：

```go
// 以 Anthropic 为例
type MessageResponse struct {
    providers.RawOnlyMessage              // 提供 Raw() 实现
    anthropic.Message                     // 嵌入 SDK 类型
    // 无需额外字段（Anthropic 的思考内容在 content blocks 中自带）
}

func (m *MessageResponse) MessageContent() []llm.MessageContentPart {
    // 从 anthropic.Message.Content 转换为内部格式
    // text block → llm.TextPart
    // thinking block → llm.ReasoningPart
}
```

**理由**：
- `RawOnlyMessage` 嵌入提供 `Raw()` 的通用实现（与 OpenAI 一致）
- SDK 类型嵌入避免了手动定义大量响应结构体
- `MessageContent()` 方法封装了从 API 特定格式到内部 `llm.MessageContentPart` 的转换逻辑

### 决策 7：流式 Decoder 的 Next() 方法使用迭代器模式

**选择**：流式 Decoder 内部维护 `bufio.Scanner`（或等效的行读取器），每次 `Next()` 调用读取并解析一个 chunk/event，返回对应的 `Message`。没有更多数据时返回 `io.EOF`。

这与 OpenAI 的 `ChatCompletionChunkDecoder` 模式完全一致：
- Gemini: SSE 行格式（`data: {...}\n`）→ 每行一个 chunk
- Ollama: NDJSON 行格式 → 每行一个 chunk，`done: true` 后返回 `io.EOF`
- Anthropic: SSE 事件格式（`event:` + `data:` + 空行）→ 每个事件一个 chunk

**理由**：driver 层的 `handleStreamResponse()` 通过统一的 `for { data, err := decoder.Next() }` 循环处理所有 provider，无需感知底层流式格式差异。

## 风险 / 权衡

- **[风险] Gemini URL 模板与通用 BaseURL 处理冲突**：Gemini 的 URL 是 `/models/{model}:generateContent`，不是固定的 API 路径。`RequestBuilder.WithBaseURL()` 需要将 model 名插入 URL。driver 层先调用 `WithBaseURL()` 再调用 `WithModel()`，顺序依赖正确。**缓解**：在 `WithModel()` 中重新构建完整 URL（类似 OpenAI 在 `WithBaseURL()` 中追加 `/chat/completions`，Gemini 改为追加 `/models/{model}:generateContent`）。

- **[风险] Anthropic SSE 事件边界解析**：与 OpenAI/Gemini 的简单行格式不同，Anthropic 流式使用标准 SSE（事件以空行分隔，可能包含多行 data）。**缓解**：参考现有 `resp_handler_anthropic.go` 中已验证的 SSE 解析逻辑，在 decoder 中实现同样的事件缓冲状态机。

- **[风险] Ollama Options 结构体嵌套**：Ollama 的 Temperature、TopP 等参数嵌套在 `Options` 子结构体中，与其他 provider 的扁平参数风格不同。在 `RequestOptions` 中需要保持扁平 CLI flags，但在 `BuildBody()` 中组装为嵌套结构。**缓解**：`RequestOptions.AddFlags()` 保持扁平，`RequestBuilder.WithOptions()` 中负责组装嵌套结构。这是现有 `pkg/commands/ollama.go` 已解决的问题。

- **[权衡] 不修改 provider 核心接口**：三个 provider 的某些特殊处理（如 Anthropic 的 system 消息分离）在 `WithMessages()` 内部完成，driver 层无感知。这保持了接口简洁，但意味着每个 `WithMessages()` 实现需要自行处理 role 过滤/分组。这是已有模式（Gemini 已在 `WithMessages()` 中分离 system 消息到 `systemInstruction`）。

## 迁移计划

1. 先创建各 provider 包，实现完整功能
2. 在 `root.go` 中切换命令注册方式（旧的注释掉，新的激活）
3. 运行代码质量检查（`go fmt`、`go vet`、`go test`）
4. 手动验证三个 CLI 命令的功能一致性
5. 旧代码暂不删除（本变更范围外）

回滚策略：恢复 `root.go` 中的命令注册方式即可切回旧实现，不影响任何数据或依赖。
