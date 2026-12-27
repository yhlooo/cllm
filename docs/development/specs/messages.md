# 通用消息与会话文件

[llm.Message](../../../pkg/llm/messages.go) 表示一条对话消息。供应商解码得到的一个事件可以贡献零个或多个内容块。[驱动](apis.md)将一轮响应合并成一条助手消息后才保存。

## 文件格式

[FileSessionStore](../../../pkg/llm/session_stores.go) 按消息顺序追加 JSON，每条一行，无外层数组、文件头或版本字段。以下示例可直接作为一段会话读取。

```jsonl
{"role":"user","content":[{"text":{"content":"查一下库存"}}]}
{"role":"assistant","content":[{"text":{"content":""}},{"toolCall":{"id":"c1","name":"mcp__shop__stock","arguments":"{\"sku\":\"A\"}"}}]}
{"role":"tool","content":[{"text":{"content":"{\"count\":3}"}}],"toolCallID":"c1"}
{"role":"assistant","content":[{"text":{"content":"库存为 3 件。"}}]}
```

- `role` 取 `system`、`user`、`assistant` 或 `tool`。`content` 是有序块数组，空时省略。`toolCallID` 位于消息顶层，关联先前助手消息中的 `toolCall.id`。
- 每块按用途填写下表中的一个字段。结构体用独立指针表示各字段，加载时不校验互斥性、角色合法性或调用关联是否完整。
- 文件只保存消息。继续会话时仍需提供模型、连接参数和工具服务。不同接口对历史的处理见[供应商适配](providers.md)。

| 块字段 | 内部字段与含义 |
| --- | --- |
| `text`、`reasoning`、`refusal` | `content` 为字符串，分别表示正文、推理和拒绝内容。可选的 `meta` 为字符串到字符串的映射。 |
| `blob` | `filename` 为文件基名，`mediaType` 为媒体类型，`content` 为文件字节的 Base64 表示。空字段省略。 |
| `toolCall` | `id` 和 `name` 标识调用和工具。`arguments` 保存 JSON 字符串，`meta` 保存供应商附加信息，后两者为空时省略。 |

附件一次性读入内存。媒体类型先按扩展名判断，再尝试文件特征，最后回退到 `application/octet-stream`。会话保存附件本身，回放无需重读原路径。文件还可能包含推理、工具参数和结果。

## 助手消息合并规则

`AssistantMessage` 按以下固定顺序生成内容，因此不能从会话还原流式事件的交错顺序。

1. 带非空 `meta` 的推理块按出现顺序独立保留，即使摘要为空。
2. 其余推理文本直接拼接，结果非空才生成一块。
3. 正文直接拼接，始终生成一个文本块。仅有工具调用时也会出现空正文。
4. 拒绝文本直接拼接，结果非空才生成一块。
5. 每个带非空 ID 的调用开始一个新块，保留名称、参数和元数据。无 ID 的片段只把参数追加到最近一个调用，之前没有调用则忽略。通用合并器不按索引区分交错的参数片段。

该合并过程不保留二进制块。供应商需要回放的独立推理项和调用签名分别通过 `reasoning.meta` 和 `toolCall.meta` 保存。

## 读写边界

- 首次读写按读写、创建、追加模式打开文件，创建权限参数为 `0644`，不创建父目录。`Load` 每次回到文件开头，连续解码 JSON 值，允许以空白分隔。
- 解码失败时存储层返回已读消息和错误，驱动终止调用。每次 `Add` 单独追加一条，失败时不回滚先前记录。具体写入时机见[一轮调用与一次尝试](apis.md)。
- 未指定路径时使用 `DiscardSessionStore`，加载得到空历史，写入和关闭均无操作。同一次工具循环仍在内存中保留前几轮消息。
