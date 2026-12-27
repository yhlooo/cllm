# 本地模拟服务

在两个终端分别运行 `go run ./tools/mockllm` 和 `go run ./tools/mockmcp -mode http`，即可在本地调试模型请求和 MCP 工具调用。两个服务独立运行。MCP 服务保留原有的 Echo 工具，默认使用 stdio。HTTP 和 SSE 模式默认监听 `localhost:8001`，可通过 `-http` 修改。

模型服务默认监听 `localhost:8000`，可通过 `-l` 修改。使用 provider 的 `WithBaseURL` 时，按下表设置前缀。所有端点使用 POST。

| API | URL 前缀 | provider 追加的路径 |
| --- | --- | --- |
| OpenAI Chat Completions | `http://localhost:8000/openai/v1` | `/chat/completions` |
| OpenAI Responses | `http://localhost:8000/openai/v1` | `/responses` |
| Anthropic Messages | `http://localhost:8000/anthropic` | `/v1/messages` |
| Gemini | `http://localhost:8000/gemini/v1beta` | `/models/{model}:generateContent` |
| Ollama | `http://localhost:8000/ollama` | `/api/chat` |

模型服务按顺序拼接最后一条用户消息中的文本片段并原样返回。Responses 也接受字符串形式的 `input`。没有用户文本时返回空字符串。模型名仅用于响应字段，服务忽略鉴权、生成参数和工具定义。请求体上限为 32 MiB。

OpenAI 和 Anthropic 通过 `stream: true` 开启 SSE。Gemini 的流式请求使用 `/models/{model}:streamGenerateContent?alt=sse`。Ollama 默认返回 NDJSON，指定 `stream: false` 时返回单个 JSON 对象。每次流式响应发送一个文本增量，再按对应协议结束输出。

`tools/mockllm/main_test.go` 使用各 provider 的请求构造器和响应解码器验证两种输出模式。测试通过 `httptest.ResponseRecorder` 直接调用 HTTP handler，检查多轮消息中的中文、换行和多段文本能否完整写入会话。
