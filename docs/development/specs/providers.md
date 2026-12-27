# 供应商适配

本文记录 cllm 的请求构造、解码和[会话回放](messages.md)行为。表中列出的附件类型表示客户端能构造相应请求，服务端是否接受取决于具体模型。

## 请求地址与认证

[调用驱动](apis.md)先设置前缀，再用非空的 `--url` 覆盖完整地址。默认使用 POST 和 `Content-Type: application/json`。下表认证头仅在密钥非空时添加，最后应用自定义请求头。

| 命令 | 默认前缀 | 追加路径 | 认证头 |
| --- | --- | --- | --- |
| `openai chats` | `https://api.openai.com/v1` | `/chat/completions` | `Authorization: Bearer <key>` |
| `openai responses` | `https://api.openai.com/v1` | `/responses` | `Authorization: Bearer <key>` |
| `gemini generate` | `https://generativelanguage.googleapis.com/v1beta` | `/models/<model>:generateContent` | `X-Goog-Api-Key: <key>` |
| `ollama chat` | `http://localhost:11434` | `/api/chat` | `Authorization: Bearer <key>` |
| `anthropic messages` | `https://api.anthropic.com` | `/v1/messages` | `x-api-key: <key>` |

Gemini 流式路径为 `/models/<model>:streamGenerateContent?alt=sse`，指定完整 URL 时不会自动补查询串。其余接口通过请求体的 `stream` 字段启用流式模式。

## 消息转换

| 接口 | 系统消息 | 用户附件 | 工具结果 |
| --- | --- | --- | --- |
| Chat Completions | 按原序保留 `system` | 图片用数据 URL，音频支持 `audio/mpeg`、`audio/wav`、`audio/vnd.wave`，其他音频报错。其余按文件发送 | `tool` 消息关联调用 ID |
| Responses | 最后一条覆盖 `instructions` | 图片转 `input_image`，音频报错，其余转带文件名的 `input_file` | `function_call_output` 关联 `call_id` |
| Gemini | 合并到 `systemInstruction` | 转为带 MIME 类型的内联数据 | `user` 中的 `functionResponse`，必须能按 ID 找到工具名 |
| Ollama | 保留 `system` | 仅图片，Base64 放入 `images`，文本另行拼接 | `tool` 消息，找不到名称时省略 `tool_name` |
| Anthropic | 收集到顶层 `system` | 仅图片，转为 Base64 图片块 | 连续结果合为一条 `user` 消息中的多个 `tool_result` 块 |

## 接口专有参数与回放

以下列出各接口在[通用选项](cli-usages.md)之外注册的参数。五个接口都提供 `--temperature`、`--top-p`，仅 Responses 会区分显式传入的零值和未设置。其余四个接口在这两个参数为零时跳过赋值。

### OpenAI Chat Completions

- [供应商选项](../../../pkg/providers/openai/chatcompletions/provider.go)中 `--reasoning-field` 默认是 `reasoning_content`。会话提取只取首个 choice。非流式从响应顶层扩展字段读取推理，流式从首个 choice 的 delta 扩展字段读取。回放时按配置的字段名写入助手消息。
- [请求选项](../../../pkg/providers/openai/chatcompletions/request_options.go)包括 `--reasoning-effort`、`--max-tokens`、`--max-completion-tokens`、`--prompt-cache-key`、`--logprobs`、`--top-logprobs`、`--n`、`--safety-identifier`、`--modalities`、`--stop`、`--response-format`、`--seed`、`--frequency-penalty`、`--presence-penalty`、`--store`、`--service-tier`、`--stream-include-usage`、`--prediction`。
- [构造器](../../../pkg/providers/openai/chatcompletions/request_builder.go)仅对 `--response-format text` 和 `json` 设置响应格式，后者请求 JSON 对象。`--store` 仅开启时写入请求。

### OpenAI Responses

- [请求选项](../../../pkg/providers/openai/responses/provider.go)还有 `--max-output-tokens`、`--reasoning-effort`、`--reasoning-summary` 和 `--store`。[构造器](../../../pkg/providers/openai/responses/request_builder.go)要求至少一个 `input` 项，单独设置系统提示不满足条件。工具声明使用非严格模式，缺少输入 schema 时补空对象 schema。
- 默认显式发送 `store: false`。此时只要有工具、指定推理强度或指定摘要模式，就在 `include` 中请求 `reasoning.encrypted_content`。服务端存储开关与本地会话文件相互独立。
- [消息转换](../../../pkg/providers/openai/responses/messages.go)将摘要文本与原始推理项分别保存到 `reasoning.content` 和 `reasoning.meta["openai.responses.reasoning"]`。回放只使用后者恢复推理项。工具调用以 `call_id` 关联结果，流式组装参数时使用输出项 ID。

### Gemini

- [专有参数](../../../pkg/providers/gemini/request_options.go)包括 `--top-k`、`--max-output-tokens`、`--stop`、`--seed`、`--frequency-penalty`、`--presence-penalty`、`--response-mime-type`、`--candidate-count`、`--thinking`、`--thinking-budget`。开启思考或预算为正时设置 `includeThoughts`，仅正预算写入请求。
- [构造器](../../../pkg/providers/gemini/request_builder.go)合并相邻同角色内容，助手映射为 `model`。工具结果无法解码为 JSON 对象时用 `output` 字段包装原文。工具参数 schema 中的布尔型 `additionalProperties` 会被移除。
- [会话提取](../../../pkg/providers/gemini/messages.go)使用首个候选。缺失的调用 ID 按响应内的计数补为 `call-0`、`call-1` 等，流式计数跨片段延续。工具签名以 Base64 保存在 `toolCall.meta.thoughtSignature`，回放时解码。推理文本按普通文本回传。

### Ollama

- [专有参数](../../../pkg/providers/ollama/request_options.go)包括 `--format`、`--keep-alive`、`--think`、`--logprobs`、`--top-logprobs`、`--top-k`、`--num-predict`、`--stop`、`--seed`。
- [构造器](../../../pkg/providers/ollama/request_builder.go)把采样参数放入 `options`。`--format` 按字符串传递。`--think` 的 `true`、`false` 转为布尔值，其他非空值保留为字符串。[响应](../../../pkg/providers/ollama/messages.go)中缺失的工具调用 ID 按函数索引补为 `call-<index>`。

### Anthropic

- [专有参数](../../../pkg/providers/anthropic/request_options.go)包括 `--anthropic-version`（默认 `2023-06-01`）、`--anthropic-beta`、`--max-tokens`（默认 4096）、`--top-k`、`--stop`、`--thinking`、`--thinking-budget`。前两项控制同名请求头。
- [构造器](../../../pkg/providers/anthropic/request_builder.go)在开启思考或预算为正时启用思考并传入预算，不自动补足最低预算。回放跳过助手推理块。工具调用的空参数或 `null` 转为空对象。工具结果统一传入普通结果块，错误信息保留在文本中。

## 流式解码与输出边界

[通用格式化器](../../../pkg/providers/formatters.go)对解码后的 `Raw()` 做缩进或直接写出。下表中的数据边界也适用于判断流中断时能否保存助手消息。

| 解码器 | 事件与结束条件 |
| --- | --- |
| [Chat Completions](../../../pkg/providers/openai/chatcompletions/decoder.go) | 逐行去掉可选的 `data:` 前缀并跳过空行，遇到 `[DONE]` 或正常文件尾结束。每个 JSON 值后补换行。 |
| [Responses](../../../pkg/providers/openai/responses/decoder.go) | 返回 SSE 事件的数据部分，不补分隔符。必须收到 `response.completed`，提前结束、失败、不完整和错误事件均报错。 |
| [Gemini](../../../pkg/providers/gemini/decoder.go) | 逐行去掉可选的 `data:` 前缀，跳过空行，JSON 后补换行，读到文件尾结束。 |
| [Ollama](../../../pkg/providers/ollama/decoder.go) | 按 NDJSON 读取非空行并补换行，读到文件尾结束，不以 `done` 字段停止读取。 |
| [Anthropic](../../../pkg/providers/anthropic/decoder.go) | 空行分隔 SSE 事件，跳过 `ping`、`message_start` 和 `message_stop`，读到文件尾结束。当前实现解析后先清空数据行再构造 `RawData`，所以每个返回事件的 `raw` 只有换行，`json` 在首个返回事件处格式化失败。可读输出使用已解析的事件。 |

Responses 的文本和拒绝增量立即进入会话内容缓冲区，推理摘要增量仅供显示。完成时优先读取完整响应的 `output`，缺失才使用已收集的 `response.output_item.done`。已显示的消息项不重复追加，推理项和工具调用在此时加入。组装工具调用时优先使用完成项中的参数，其次使用参数完成事件，最后拼接参数增量。相关用例见 [Responses 测试](../../../pkg/providers/openai/responses/responses_test.go)。
