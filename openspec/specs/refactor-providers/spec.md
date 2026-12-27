# Refactor Providers

## Purpose

定义 LLM provider 从旧架构（`pkg/llm/` 紧耦合模式）迁移到 provider + driver 分离架构的重构约束。确保重构过程中用户可见行为完全不变，旧代码妥善保留。

## Requirements

### Requirement: Provider 接口实现

Gemini、Ollama、Anthropic 各自的 `pkg/providers/<name>/` 包 SHALL 完整实现 `providers.Provider` 接口，包括 `NewRequestBuilder()`、`NewDecoder()`、`NewFormatter()`、`NewOptions()`、`NewRequestOptions()`、`SetOptions()` 方法。

#### Scenario: CLI 命令功能不变

- **WHEN** 用户通过 `cllm gemini generate`、`cllm ollama chat`、`cllm anthropic messages` 子命令发送请求
- **THEN** 命令行为 SHALL 与重构前完全一致，包括：所有 CLI 参数可用且语义不变、输出格式（human-readable / json / raw）不变、会话持久化行为不变、dry-run 输出不变

### Requirement: 旧代码保留不删除

重构后旧代码文件 SHALL 保留在原位置，但不再被任何代码路径调用。

#### Scenario: 旧代码文件仍存在

- **WHEN** 重构完成后检查文件系统
- **THEN** `pkg/llm/req_gemini.go`、`pkg/llm/req_ollama.go`、`pkg/llm/req_anthropic.go` 及对应的 `format_*.go`、`resp_handler_*.go` 文件 SHALL 仍然存在
- **AND** `pkg/commands/gemini.go`、`pkg/commands/ollama.go`、`pkg/commands/anthropic.go`、`pkg/commands/openai.go` SHALL 仍然存在
