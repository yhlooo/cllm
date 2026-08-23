package ollama

import (
	"testing"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// buildChatRequest 构建请求体并转为 ChatRequest 结构
func buildChatRequest(t *testing.T, builder providers.RequestBuilder) ChatRequest {
	t.Helper()

	body, err := builder.BuildBody()
	if err != nil {
		t.Fatalf("BuildBody error: %v", err)
	}
	req, ok := body.(ChatRequest)
	if !ok {
		t.Fatalf("expect ChatRequest, got: %T", body)
	}
	return req
}

// TestRequestBuilderWithTools 测试工具声明注入
func TestRequestBuilderWithTools(t *testing.T) {
	builder := NewRequestBuilder().WithTools([]llm.ToolDesc{
		{
			Name:        "mcp__example__Echo",
			Description: "Return the input content as is",
			InputSchema: map[string]any{"type": "object"},
		},
	})

	req := buildChatRequest(t, builder)
	if len(req.Tools) != 1 {
		t.Fatalf("expect 1 tool, got: %d", len(req.Tools))
	}
	tool := req.Tools[0]
	if tool.Type != "function" {
		t.Errorf("expect type function, got: %q", tool.Type)
	}
	if tool.Function.Name != "mcp__example__Echo" {
		t.Errorf("expect name %q, got: %q", "mcp__example__Echo", tool.Function.Name)
	}
	if tool.Function.Description != "Return the input content as is" {
		t.Errorf("unexpected description: %q", tool.Function.Description)
	}
	if schema := tool.Function.Parameters.(map[string]any); schema["type"] != "object" {
		t.Errorf("unexpected parameters: %v", tool.Function.Parameters)
	}
}

// TestRequestBuilderAssistantToolCall 测试 assistant 消息中的工具调用转换
func TestRequestBuilderAssistantToolCall(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.TextPart("Let me call the tool."),
			llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{"content":"hi"}`),
		),
	)

	req := buildChatRequest(t, builder)
	if len(req.Messages) != 1 {
		t.Fatalf("expect 1 message, got: %d", len(req.Messages))
	}
	msg := req.Messages[0]
	if msg.Role != "assistant" {
		t.Fatalf("expect role assistant, got: %q", msg.Role)
	}
	if msg.Content != "Let me call the tool." {
		t.Errorf("unexpected content: %q", msg.Content)
	}
	if len(msg.ToolCalls) != 1 {
		t.Fatalf("expect 1 tool call, got: %d", len(msg.ToolCalls))
	}
	call := msg.ToolCalls[0]
	if call.ID != "toolu_1" {
		t.Errorf("expect id toolu_1, got: %q", call.ID)
	}
	if call.Function.Name != "mcp__example__Echo" {
		t.Errorf("expect name mcp__example__Echo, got: %q", call.Function.Name)
	}
	if args := call.Function.Arguments.(map[string]any); args["content"] != "hi" {
		t.Errorf("unexpected arguments: %v", call.Function.Arguments)
	}
}

// TestRequestBuilderAssistantToolCallEmptyArguments 测试空参数按空对象处理
func TestRequestBuilderAssistantToolCallEmptyArguments(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("toolu_1", "mcp__example__Echo", "")),
	)

	req := buildChatRequest(t, builder)
	args := req.Messages[0].ToolCalls[0].Function.Arguments
	argsMap, ok := args.(map[string]any)
	if !ok || len(argsMap) != 0 {
		t.Errorf("expect empty arguments object, got: %v", args)
	}
}

// TestRequestBuilderToolResult 测试工具结果消息转换
func TestRequestBuilderToolResult(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{}`)),
		llm.ToolCallResultMessage("toolu_1", `{"content":"hi"}`),
	)

	req := buildChatRequest(t, builder)
	if len(req.Messages) != 2 {
		t.Fatalf("expect 2 messages, got: %d", len(req.Messages))
	}
	result := req.Messages[1]
	if result.Role != "tool" {
		t.Fatalf("expect role tool, got: %q", result.Role)
	}
	if result.ToolName != "mcp__example__Echo" {
		t.Errorf("expect tool_name mcp__example__Echo, got: %q", result.ToolName)
	}
	if result.Content != `{"content":"hi"}` {
		t.Errorf("unexpected content: %q", result.Content)
	}
}

// TestRequestBuilderToolResultMissingName 测试找不到工具名时省略 tool_name
func TestRequestBuilderToolResultMissingName(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.ToolCallResultMessage("toolu_1", `{"content":"hi"}`),
	)

	req := buildChatRequest(t, builder)
	if req.Messages[0].ToolName != "" {
		t.Errorf("expect tool_name omitted, got: %q", req.Messages[0].ToolName)
	}
}
