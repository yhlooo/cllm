package anthropic

import (
	"encoding/json"
	"testing"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// buildBodyJSON 构建请求体并解析为通用 JSON 结构
func buildBodyJSON(t *testing.T, builder providers.RequestBuilder) map[string]any {
	t.Helper()

	body, err := builder.BuildBody()
	if err != nil {
		t.Fatalf("BuildBody error: %v", err)
	}

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body error: %v", err)
	}

	ret := map[string]any{}
	if err := json.Unmarshal(raw, &ret); err != nil {
		t.Fatalf("unmarshal body error: %v", err)
	}
	return ret
}

// TestRequestBuilderWithTools 测试工具声明注入
func TestRequestBuilderWithTools(t *testing.T) {
	builder := NewRequestBuilder().WithTools([]llm.ToolDesc{
		{
			Name:        "mcp__example__Echo",
			Description: "Return the input content as is",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": map[string]any{"type": "string"},
				},
				"required":             []any{"content"},
				"additionalProperties": false,
			},
		},
	})

	body := buildBodyJSON(t, builder)
	tools, ok := body["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("expect 1 tool, got: %v", body["tools"])
	}
	tool := tools[0].(map[string]any)
	if tool["name"] != "mcp__example__Echo" {
		t.Errorf("expect name %q, got: %v", "mcp__example__Echo", tool["name"])
	}
	if tool["description"] != "Return the input content as is" {
		t.Errorf("unexpected description: %v", tool["description"])
	}

	inputSchema := tool["input_schema"].(map[string]any)
	if inputSchema["type"] != "object" {
		t.Errorf("expect input_schema.type %q, got: %v", "object", inputSchema["type"])
	}
	properties := inputSchema["properties"].(map[string]any)
	if _, ok := properties["content"]; !ok {
		t.Errorf("expect input_schema.properties.content, got: %v", properties)
	}
	required := inputSchema["required"].([]any)
	if len(required) != 1 || required[0] != "content" {
		t.Errorf("expect required [content], got: %v", required)
	}
	if additional, ok := inputSchema["additionalProperties"]; !ok || additional != false {
		t.Errorf("expect additionalProperties false, got: %v", inputSchema["additionalProperties"])
	}
}

// TestRequestBuilderAssistantToolCall 测试 assistant 消息中的工具调用转换
func TestRequestBuilderAssistantToolCall(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.TextPart("I need to call the tool."),
			llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{"content":"hi"}`),
		),
	)

	body := buildBodyJSON(t, builder)
	messages := body["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("expect 1 message, got: %d", len(messages))
	}
	msg := messages[0].(map[string]any)
	if msg["role"] != "assistant" {
		t.Fatalf("expect role assistant, got: %v", msg["role"])
	}
	blocks := msg["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("expect 2 blocks, got: %d", len(blocks))
	}
	toolUse := blocks[1].(map[string]any)
	if toolUse["type"] != "tool_use" {
		t.Errorf("expect type tool_use, got: %v", toolUse["type"])
	}
	if toolUse["id"] != "toolu_1" {
		t.Errorf("expect id toolu_1, got: %v", toolUse["id"])
	}
	if toolUse["name"] != "mcp__example__Echo" {
		t.Errorf("expect name mcp__example__Echo, got: %v", toolUse["name"])
	}
	if toolUse["input"].(map[string]any)["content"] != "hi" {
		t.Errorf("unexpected input: %v", toolUse["input"])
	}
}

// TestRequestBuilderAssistantToolCallEmptyArguments 测试空参数工具调用
func TestRequestBuilderAssistantToolCallEmptyArguments(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("toolu_1", "mcp__example__Echo", "")),
	)

	body := buildBodyJSON(t, builder)
	msg := body["messages"].([]any)[0].(map[string]any)
	block := msg["content"].([]any)[0].(map[string]any)
	input, ok := block["input"].(map[string]any)
	if !ok || len(input) != 0 {
		t.Errorf("expect empty input object, got: %v", block["input"])
	}
}

// TestRequestBuilderToolResult 测试工具结果消息转换
func TestRequestBuilderToolResult(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{"content":"hi"}`)),
		llm.ToolCallResultMessage("toolu_1", `{"content":"hi"}`),
	)

	body := buildBodyJSON(t, builder)
	messages := body["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("expect 2 messages, got: %d", len(messages))
	}

	// 工具结果必须放在 user 消息中
	result := messages[1].(map[string]any)
	if result["role"] != "user" {
		t.Fatalf("expect role user, got: %v", result["role"])
	}
	blocks := result["content"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("expect 1 block, got: %d", len(blocks))
	}
	block := blocks[0].(map[string]any)
	if block["type"] != "tool_result" {
		t.Errorf("expect type tool_result, got: %v", block["type"])
	}
	if block["tool_use_id"] != "toolu_1" {
		t.Errorf("expect tool_use_id toolu_1, got: %v", block["tool_use_id"])
	}
	if block["content"].([]any)[0].(map[string]any)["text"] != `{"content":"hi"}` {
		t.Errorf("unexpected tool result content: %v", block["content"])
	}
}

// TestRequestBuilderMultipleToolResults 测试多个工具结果合并到同一条 user 消息
func TestRequestBuilderMultipleToolResults(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{"content":"hhh"}`),
			llm.ToolCallPart("toolu_2", "mcp__example__Echo", `{"content":"ggg"}`),
		),
		llm.ToolCallResultMessage("toolu_1", `{"content":"hhh"}`),
		llm.ToolCallResultMessage("toolu_2", `{"content":"ggg"}`),
	)

	body := buildBodyJSON(t, builder)
	messages := body["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("expect 2 messages (tool results merged), got: %d", len(messages))
	}

	// 两个 tool_result 块必须在同一条 user 消息中
	result := messages[1].(map[string]any)
	if result["role"] != "user" {
		t.Fatalf("expect role user, got: %v", result["role"])
	}
	blocks := result["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("expect 2 tool_result blocks, got: %d", len(blocks))
	}
	if blocks[0].(map[string]any)["tool_use_id"] != "toolu_1" {
		t.Errorf("unexpected first block: %v", blocks[0])
	}
	if blocks[1].(map[string]any)["tool_use_id"] != "toolu_2" {
		t.Errorf("unexpected second block: %v", blocks[1])
	}
}

// TestRequestBuilderAssistantSkipEmptyText 测试空文本块被跳过
func TestRequestBuilderAssistantSkipEmptyText(t *testing.T) {
	// llm.AssistantMessage 合并后工具调用消息会残留一个空文本块
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.TextPart(""),
			llm.ToolCallPart("toolu_1", "mcp__example__Echo", `{}`),
		),
	)

	body := buildBodyJSON(t, builder)
	msg := body["messages"].([]any)[0].(map[string]any)
	blocks := msg["content"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("expect 1 block (empty text skipped), got: %d", len(blocks))
	}
	if blocks[0].(map[string]any)["type"] != "tool_use" {
		t.Errorf("expect tool_use block, got: %v", blocks[0])
	}
}
