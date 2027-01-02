# pflag 如何保留重复选项的顺序

项目使用 Cobra v1.10.2 和 pflag v1.0.10。以下结论来自[对应版本的源码](../reference/cobra-pflag.md)。

Cobra 在执行命令前合并继承的选项，调用 `Flags().Parse(args)`，随后检查帮助选项。pflag 的 `parseArgs` 依次消费参数，默认允许位置参数和选项交错。每次解析到一个选项，回调都通过 `FlagSet.Set` 调用该选项的 `Value.Set`。因此多个自定义 Value 可以向同一个切片追加记录，保留跨选项的顺序及重复项。

`FlagSet.Set` 只在首次设置某个选项时将它加入 `orderedActual`。`SortFlags=false` 时 `Visit` 按这个列表遍历，无法恢复后续重复项的位置。例如 `--choice a --criteria x --choice b --criteria y` 只会访问一次 choice 和一次 criteria。
