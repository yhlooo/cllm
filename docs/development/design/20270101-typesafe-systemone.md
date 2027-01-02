# TypeSafe System One 接入设计

`cllm typesafe systemone` 对一份 `state` 提出一道或多道具名问题，交给独立的 `drivers.TypeSafeDriver.CallSystemOne` 执行。所有题目共用一次请求，按题名关联答案，整次调用只产生一份用量。

## 为什么从 driver 分开

现有 [DefaultDriver](../../../pkg/drivers/drivers.go) 的 `ReAct` 管理历史和工具循环。即使直接调用 `CallLLM` 并关闭流式模式，驱动仍要写入会话，把解码结果转成 `llm.AssistantMessage`。[providers.Provider](../../../pkg/providers/providers.go) 也要求构造器接受消息、工具和流式开关，解码结果提供 `MessageContent()`。

System One 的调用在拿到一组完整答案时结束。若把答案转成助手文本，按题名取值、校验题型和保留评分分布都需要再解析一次。这里沿用现有的请求构造、响应解码、格式化分工，层间直接传递 System One 的请求和响应类型。[接口调查](../research/20270101-typesafe-systemone.md) · [现有调用流程](../specs/apis.md)

## 命令行

沿用 `cllm <供应商> <接口>`。在 [root.go](../../../pkg/commands/root.go) 注册 `newTypeSafeCommand()`，由它注册专用的 `newSystemOneCommand()`。命令继承根命令的上下文、语言、`-v` 和 `-o`。只绑定此次调用需要的选项，帮助中没有流式、会话、系统提示、推理展示、MCP 或采样参数。

### 同一份内容问三道题

```sh
cllm typesafe systemone -k "$TYPESAFE_API_KEY" -m jev-latest \
  '我这个月被扣了两次款，请退回多扣的金额。' \
  --noul 'billing=这条消息涉及账单吗？' \
    --true '涉及扣款或退款' \
    --false '与账单无关' \
  --choice 'tone=语气如何？' \
    --criteria 'angry=愤怒或敌对' \
    --criteria 'calm=平静或礼貌' \
  --score 'urgency=需要多快处理？' \
    --criteria '可以等' \
    --criteria '本周处理' \
    --criteria '今天处理'
```

每个题型选项开始一道新题。后续标准归最近一道题，普通选项和位置参数不切换当前题。题名必填，按第一个 `=` 拆分。重复题名、孤立标准、用错题型或重复定义同一标准时，在发送前报告具体选项和题名。score 允许多次追加相同文本。

| 开始一道题 | 可接的标准 | 编码规则 |
| --- | --- | --- |
| `--noul '题名=指令'` | `--true` 和 `--false` 各至多一次 | 按字符串键写入对象，均省略时省略 criteria |
| `--choice '题名=指令'` | 1–255 个 `--criteria '选项名=说明'` | 按首个等号拆分，选项名唯一，仅给名称时说明为 null |
| `--score '题名=指令'` | 1–10 个 `--criteria '档位说明'` | 将每个解析后的档位追加到数组，出现顺序决定从 0 开始的分值 |
| `--box '题名=指令'` | 无 | 使用图片定位功能 |

给上面的命令加上 `--dry-run`，可以在发送前检查分组。预期请求体如下，JSON 对象的键顺序仅用于展示。

```json
{
  "model": "jev-latest",
  "state": "我这个月被扣了两次款，请退回多扣的金额。",
  "questions": {
    "billing": {
      "type": "noul",
      "instructions": "这条消息涉及账单吗？",
      "criteria": {"true": "涉及扣款或退款", "false": "与账单无关"}
    },
    "tone": {
      "type": "choice",
      "instructions": "语气如何？",
      "criteria": {"angry": "愤怒或敌对", "calm": "平静或礼貌"}
    },
    "urgency": {
      "type": "score",
      "instructions": "需要多快处理？",
      "criteria": ["可以等", "本周处理", "今天处理"]
    }
  }
}
```

正常调用的默认输出示例按题目声明顺序排列。即使服务端先返回 urgency，也能按名称找回 billing 的结果。

```text
billing  0.98
tone     calm  confidence=0.70
urgency  1.7   confidence=0.55
```

### 输入来源与脚本

最多传一个位置参数。省略时从管道或重定向读取整个标准输入。若内容以 `-` 开头，可把所有选项放在前面，用 `--` 结束选项解析。

state、指令、判断题的肯定与否定标准、选择题的选项说明和评分档位都使用相同的解析规则。合法的 JSON 对象、数组和带双引号的 JSON 字符串按 JSON 传递。数字、布尔值、null 和其他文本按字符串传递，保留原有空白和换行。对象或数组中的数字保留原始精度。

```sh
# 从标准输入读取 JSON 并按题名取概率
cllm typesafe systemone -k "$TYPESAFE_API_KEY" -m jev-latest \
  --noul 'billing={"title":"涉及账单问题吗？"}' -o json \
  < ticket.json | jq '.answers.billing.noul'

# 同一题内可以混用 JSON 和文本
cllm typesafe systemone -m jev-latest --dry-run '{"message":"我被扣款两次"}' \
  --choice 'tone=语气如何？' -c 'calm={"examples":["请帮忙查一下"]}' -c 'angry=愤怒' \
  --score 'urgency=紧急程度' -c '可以等' -c '{"deadline":"今天"}'
```

`-c` 是 `--criteria` 的简写。对选择题，先按第一个等号分出选项名，再解析说明。对评分题，每个 `-c` 代表一个档位，数组形式的档位也只占一个分值。

### 图片

```sh
cllm typesafe systemone -k "$TYPESAFE_API_KEY" -m jev-preview \
  --allow-images -a 'receipt_01=receipt.png' '这是收据 receipt_01' \
  --box 'total=定位总金额'
```

`-a/--attachment 占位符=路径` 可重复，按首个等号拆分。每个占位符唯一，可用于 state、指令或标准。保留原文，由服务端替换占位符。命令层读取本地 PNG/JPEG，分配唯一分段名（如 `image_1`），生成 `assets.receipt_01 = {"type":"image","part":"image_1"}` 和对应的图片字节。只有显式指定的文件会被读取。

## 分层与接口

```text
pkg/commands                          解析输入，确定题目显示顺序
    │ systemone.Request + drivers.CallSystemOneOptions
    ▼
pkg/drivers.TypeSafeDriver            预演或发送一次请求，管理响应体和输出
    │
    ├── systemone.BuildRequest        请求校验、URL、请求头和 body
    ├── systemone.DecodeResponse      完整响应 → 按题名索引的答案
    ├── systemone.DecodeError         HTTP 错误 → 包含字段路径的错误
    └── systemone.Format              答案或原始响应 → io.Writer
        pkg/providers/typesafe/systemone
```

### 命令层

[typesafe.go](../../../pkg/commands/typesafe.go) 定义命令和输入来源。[systemone_questions.go](../../../pkg/commands/systemone_questions.go) 处理题目选项。每个命令实例持有一份有序记录，七个题目相关 flag 通过 `pflag.Value.Set` 追加选项名和原始值。在 `RunE` 中顺序遍历，按题分组，生成题名列表和 questions 映射。保留 Cobra 的帮助和普通参数解析。题目语法、文件路径及 stdin 到此为止。[pflag 顺序调查](../research/20270101-pflag-order.md)

命令层负责解析内容和分组，检查重复题名、重复选项名和错误的选项归属。协议包统一校验题型和标准。帮助和用户可见错误按项目约定在所属包的 `i18n.go` 定义中英文消息。

### 专用 driver

[TypeSafeDriver](../../../pkg/drivers/typesafe.go) 与 `DefaultDriver` 并列。一次调用的输入和显示顺序都通过入参传递，driver 只保存输出配置。

```go
type TypeSafeDriver struct {
    Output      io.Writer
    DebugOutput io.Writer
    Verbose     bool
}

type CallSystemOneOptions struct {
    BaseURL, URL, APIKey string
    Headers              []string
    AllowImages          bool
    AllowLongContext     bool
    ImageParts           map[string][]byte
    QuestionOrder        []string
    OutputFormat         providers.OutputFormat
    DryRun               bool
}

func (d *TypeSafeDriver) CallSystemOne(
    ctx context.Context, in systemone.Request, opts CallSystemOneOptions,
) error
```

模型属于 `systemone.Request`。本地图片分段单独传递，避免文件路径、图片字节和显示顺序混入 JSON。命令通过 `cmd.OutOrStdout()` 和 `cmd.ErrOrStderr()` 提供写入目标。调用结束后 CLI 只需要成功或错误，格式化前的完整结果由协议包的解码函数提供。

### 协议包

`pkg/providers/typesafe/systemone` 用具体类型和函数表达一个端点。它只接收已解析的值，独立于 Cobra、driver 和对话消息接口。只有一种请求和一份完整响应，调用点可直接使用以下函数。

```go
// request_builder.go
type PreparedRequest struct {
    HTTP *http.Request
    JSON json.RawMessage
}

func BuildRequest(ctx context.Context, in Request, opts RequestOptions) (*PreparedRequest, error)

// decoder.go
func DecodeResponse(r io.Reader, questions map[string]Question) (*Response, error)
func DecodeError(status int, r io.Reader) error

// formatters.go
func Format(w io.Writer, format providers.OutputFormat, resp *Response, order []string) error
```

- `types.go` 定义请求、题目、资产、响应、答案和用量。`Request` 包含 `Model`、`State`、`Questions`、`Assets`。`State`、`Question.Instructions` 和 `Question.Criteria` 用 `json.RawMessage` 保留多种合法 JSON 形态和原始数字。纯文本通过 JSON 编码生成字符串。构造请求时按 `Question.Type` 校验标准的形态、数量和元素类型。
- `RequestOptions` 只包含地址、认证、已解析的 `http.Header`、图片分段和两个功能开关。driver 复用 [parseHeader](../../../pkg/drivers/drivers.go) 处理 `-H`。`PreparedRequest.JSON` 是直接发送或写入 multipart 首段的那份 JSON。driver 预演时读取它，正常发送时只把 `HTTP` 交给客户端。
- `Response` 持有 `Model`、`Usage`、`Answers` 和原始响应字节。`Answers` 按题名索引，根据 `type` 分别解码为 `NoulAnswer`、`ChoiceAnswer`、`ScoreAnswer`、`BoxAnswer`。数值零是合法答案，校验必填字段时要区分缺失和零。`BoxAnswer.Confidence` 用 `*float64` 表示可空值。解析时保留概率分布、评分图例和小数分值。
- 输出格式沿用 `providers.OutputFormat` 常量。现有 [JSONFormatter 和 RawFormatter](../../../pkg/providers/formatters.go) 要求输入实现 `providers.Message`。System One 的格式化函数直接对原始字节调用 `json.Indent` 或 `Write`，省去对话消息转换。

## 一次调用的执行顺序

1. driver 校验输出格式，解析自定义头，调用 `BuildRequest`。构造器校验必填字段、题型、图片及模型，使用传入的 context 构造 POST 请求。所有题目放在同一个 JSON 对象里。
2. `--dry-run` 输出缩进后的请求 JSON 后结束。预演和发送共用一次编码结果，multipart 展示首段 JSON，内嵌图片的 `data_base64` 在展示副本中替换为长度说明。预演不要求密钥，driver 负责关闭未发送的请求体。
3. 正常调用使用 `http.DefaultClient.Do`，沿用根命令配置的 HTTP 传输。拿到响应后立即安排关闭响应体。取消、传输失败和服务端错误直接返回，driver 不自动重试。
4. HTTP 200 时一次读取响应。按题名核对答案集合，再核对各题类型。缺题、多题、题型错配或响应损坏时返回错误。全部通过后才格式化，避免把半组结果写入管道。输出写入失败向上传递。
5. 其他状态交给 `DecodeError`。400 提取字符串或对象形式的 `detail`，422 逐项展示 `loc` 和 `msg`，其余情况附状态码和有长度限制的响应摘要。错误沿 `RunE` 返回入口统一输出，stdout 留给成功结果和预演。失败返回非零，概率高低与退出码无关。

### HTTP 细节

| 输入 | 行为 |
| --- | --- |
| `-b/--base-url`、`-u/--url` | 默认前缀 `https://api.typesafe.ai`，追加 `/v1/systemone`。非空完整 URL 优先，保留查询串 |
| `-k/--api-key`、`-H/--header` | 非空密钥生成 Bearer 头。沿用现有 CLI 显式传入密钥的习惯，示例中的环境变量由 shell 展开。同名自定义头成组覆盖默认值 |
| `-m/--model` | 写入请求体。与 URL 查询串中的模型同时出现时要求一致。允许只在 URL 中指定，两处均缺失时提示指定模型 |
| `--allow-images`、`--allow-long-context` | 分别设置 `TypeSafe-Danger-Zone-Images: true`、`TypeSafe-Danger-Zone-Long-Context: true`。有 assets 或 box 时检查最终图片头。显式开关和自定义头冲突时报错 |
| 请求体 | 普通请求及内嵌 Base64 图片使用 JSON。本地图片使用 multipart，首段为 `request`、类型为 `application/json`，其后每张图独占一段。校验 part 和图片一一对应。Content-Type 必须与编码及 boundary 匹配 |

### 输出

`human-readable` 每题一行。noul 显示肯定概率，choice 显示选项名及置信度，score 显示期望分及置信度，box 显示具名的 top、bottom、left、right 归一化坐标以及可空置信度。缺省显示顺序按题名排序。

`-o json` 对完整原始响应缩进并追加换行，保留未知字段、实际模型、用量及答案明细。`-o raw` 写入成功响应原始字节。两种格式都按服务端的对象结构输出。

`-v` 与 LLM 命令共用 `printRequest` 和 `printResponse`，向 stderr 输出含查询串的请求行、全部请求头原值（包括 Authorization 和自定义头）、请求体、响应状态和完整响应头。JSON 按行缩进并添加 `> ` 前缀，multipart 直接输出含边界和图片字节的原始请求体。与 `--dry-run` 同用时，预演正文只写入 stdout。

## 验收场景

[命令测试](../../../pkg/commands/typesafe_test.go) 从根命令发起请求，[协议测试](../../../pkg/providers/typesafe/systemone/systemone_test.go) 检查标准边界、答案完整性及写入错误。

| 层次 | 要验证的行为 |
| --- | --- |
| 命令 | 用开头的混合题示例做预演，核对 JSON。再连续给出两道 choice，中间插入 `-m`，确认重复标准归属正确。覆盖带等号的说明、重复题名、长短选项混用和不支持的对话选项 |
| 请求构造 | 相同的 state 通过位置参数和标准输入生成等价请求。检查 URL 覆盖、模型冲突、嵌套 state、评分顺序及上下限。解析 multipart 并逐段核对图片、首段及请求头 |
| driver | 用 `httptest.Server` 统计调用次数。多题成功一次，预演和本地错误零次，429 或 5xx 一次。验证取消能中止调用，错误和调试信息不混入 stdout |
| 解码和输出 | 返回乱序答案、概率 0、小数评分和空置信度。验证文本顺序、JSON 扩展字段和 raw 字节。用缺题、错型、400 和 422 确认错误路径，模拟写入失败 |
