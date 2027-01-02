# System One 题目选项

`cllm typesafe systemone` 使用位置参数传入 state。每个 `--noul`、`--choice`、`--score` 或 `--box` 开始一道题，值为 `题名=指令`。题名在单次请求中唯一。普通选项与位置参数可以穿插，只有新题会切换当前题。

```sh
cllm typesafe systemone -m jev-latest '我被重复扣款了' \
  --noul 'billing=涉及账单吗？' --true '扣款或退款' --false '其他问题' \
  --choice 'tone=语气如何？' --criteria 'calm=平静' --criteria 'angry=愤怒' \
  --score 'urgency=有多紧急？' --criteria '可以等' --criteria '今天处理'
```

按[接口定义](https://docs.typesafe.ai/api/system-one.md)，`--true` 和 `--false` 仅用于 noul，各至多一次。choice 的 `--criteria` 按首个等号拆分选项名和说明，允许仅给选项名，此时说明为 null。score 的 `--criteria` 保留完整文本，按出现顺序从 0 编号。box 不接收标准。

用 `Flags().Var` 注册题目相关选项，每个 Value 在 `Set` 中把选项名和原始值追加到命令实例共享的切片。普通选项沿用现有绑定。[解析顺序依据](../research/20270101-pflag-order.md)

在 `RunE` 中按顺序构造题目，在切换题目和输入结束时检查上一题的标准数量。choice 允许 1–255 个选项，score 允许 1–10 档。遇到孤立标准、题型不匹配、重复题名或重复选项名时给出具体错误。需要结构化指令或标准时使用完整 JSON 请求。
