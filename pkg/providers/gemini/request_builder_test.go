package gemini

import (
	"testing"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

// buildGeminiRequest 构建请求体并转为 geminiRequest 结构
func buildGeminiRequest(t *testing.T, builder providers.RequestBuilder) geminiRequest {
	t.Helper()

	body, err := builder.BuildBody()
	if err != nil {
		t.Fatalf("BuildBody error: %v", err)
	}
	req, ok := body.(geminiRequest)
	if !ok {
		t.Fatalf("expect geminiRequest, got: %T", body)
	}
	return req
}

// TestRequestBuilderWithTools 测试工具声明注入
func TestRequestBuilderWithTools(t *testing.T) {
	inputSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"content": map[string]any{"type": "string"},
		},
		"required": []any{"content"},
	}
	builder := NewRequestBuilder().WithTools([]llm.ToolDesc{
		{
			Name:        "mcp__example__Echo",
			Description: "Return the input content as is",
			InputSchema: inputSchema,
		},
	})

	req := buildGeminiRequest(t, builder)
	if len(req.Tools) != 1 {
		t.Fatalf("expect 1 tool, got: %d", len(req.Tools))
	}
	decls := req.Tools[0].FunctionDeclarations
	if len(decls) != 1 {
		t.Fatalf("expect 1 function declaration, got: %d", len(decls))
	}
	decl := decls[0]
	if decl.Name != "mcp__example__Echo" {
		t.Errorf("expect name %q, got: %q", "mcp__example__Echo", decl.Name)
	}
	if decl.Description != "Return the input content as is" {
		t.Errorf("unexpected description: %q", decl.Description)
	}
	// Schema 应原样透传到 ParametersJsonSchema
	if decl.ParametersJsonSchema == nil {
		t.Errorf("expect ParametersJsonSchema set")
	} else if schema := decl.ParametersJsonSchema.(map[string]any); schema["type"] != "object" {
		t.Errorf("unexpected schema: %v", decl.ParametersJsonSchema)
	}
}

// TestRequestBuilderAssistantToolCall 测试 assistant 消息中的工具调用转换
func TestRequestBuilderAssistantToolCall(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.TextPart("Let me call the tool."),
			llm.ToolCallPart("call-0", "mcp__example__Echo", `{"content":"hi"}`),
		),
	)

	req := buildGeminiRequest(t, builder)
	if len(req.Contents) != 1 {
		t.Fatalf("expect 1 content, got: %d", len(req.Contents))
	}
	content := req.Contents[0]
	if content.Role != "model" {
		t.Fatalf("expect role model, got: %q", content.Role)
	}
	if len(content.Parts) != 2 {
		t.Fatalf("expect 2 parts, got: %d", len(content.Parts))
	}
	call := content.Parts[1].FunctionCall
	if call == nil {
		t.Fatalf("expect functionCall part, got: %+v", content.Parts[1])
	}
	if call.ID != "call-0" || call.Name != "mcp__example__Echo" {
		t.Errorf("unexpected function call: %+v", call)
	}
	if call.Args["content"] != "hi" {
		t.Errorf("unexpected args: %v", call.Args)
	}
}

// TestRequestBuilderToolResult 测试工具结果消息转换
func TestRequestBuilderToolResult(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("call-0", "mcp__example__Echo", `{"content":"hi"}`)),
		llm.ToolCallResultMessage("call-0", `{"content":"hi"}`),
	)

	req := buildGeminiRequest(t, builder)
	if len(req.Contents) != 2 {
		t.Fatalf("expect 2 contents, got: %d", len(req.Contents))
	}

	// 工具结果必须放在 user 角色消息中
	result := req.Contents[1]
	if result.Role != "user" {
		t.Fatalf("expect role user, got: %q", result.Role)
	}
	if len(result.Parts) != 1 {
		t.Fatalf("expect 1 part, got: %d", len(result.Parts))
	}
	response := result.Parts[0].FunctionResponse
	if response == nil {
		t.Fatalf("expect functionResponse part, got: %+v", result.Parts[0])
	}
	if response.ID != "call-0" || response.Name != "mcp__example__Echo" {
		t.Errorf("unexpected function response: %+v", response)
	}
	if response.Response["content"] != "hi" {
		t.Errorf("unexpected response: %v", response.Response)
	}
}

// TestRequestBuilderToolResultNonObjectContent 测试非 JSON 对象的工具结果
func TestRequestBuilderToolResultNonObjectContent(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(llm.ToolCallPart("call-0", "mcp__example__Echo", `{}`)),
		llm.ToolCallResultMessage("call-0", "plain text result"),
	)

	req := buildGeminiRequest(t, builder)
	response := req.Contents[1].Parts[0].FunctionResponse
	if response.Response["output"] != "plain text result" {
		t.Errorf("expect output wrapped, got: %v", response.Response)
	}
}

// TestRequestBuilderToolResultMissingName 测试找不到工具名时报错
func TestRequestBuilderToolResultMissingName(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.ToolCallResultMessage("call-0", `{"content":"hi"}`),
	)

	if _, err := builder.BuildBody(); err == nil {
		t.Errorf("expect error when tool name not found")
	}
}

// TestRequestBuilderAssistantSkipEmptyText 测试空文本 part 被跳过
func TestRequestBuilderAssistantSkipEmptyText(t *testing.T) {
	builder := NewRequestBuilder().WithMessages(
		llm.AssistantMessage(
			llm.TextPart(""),
			llm.ToolCallPart("call-0", "mcp__example__Echo", `{}`),
		),
	)

	req := buildGeminiRequest(t, builder)
	content := req.Contents[0]
	if len(content.Parts) != 1 {
		t.Fatalf("expect 1 part (empty text skipped), got: %d", len(content.Parts))
	}
	if content.Parts[0].FunctionCall == nil {
		t.Errorf("expect functionCall part, got: %+v", content.Parts[0])
	}
}
