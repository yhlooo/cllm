package gemini

import (
	"encoding/json"
	"testing"

	"google.golang.org/genai"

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

// TestRequestBuilderAssistantToolCallThoughtSignature 测试 functionCall 回传时携带 thoughtSignature
func TestRequestBuilderAssistantToolCallThoughtSignature(t *testing.T) {
	// 模拟响应解析后带签名的情况（经 llm.AssistantMessage 合并后签名应保留）
	resp := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{
							FunctionCall: &genai.FunctionCall{
								ID:   "call-0",
								Name: "mcp__example__Echo",
								Args: map[string]any{"content": "hi"},
							},
							ThoughtSignature: []byte("sig-abc"),
						},
					},
				},
			},
		},
	}
	merged := llm.AssistantMessage(messageContentFromResponse(resp, false)...)
	if len(merged.Content) != 2 || !merged.Content[1].IsToolCall() {
		t.Fatalf("expect merged tool call part, got: %+v", merged.Content)
	}
	if string(decodeThoughtSignature(merged.Content[1].ToolCall.Meta)) != "sig-abc" {
		t.Fatalf("expect signature preserved after merge, got: %v", merged.Content[1].ToolCall.Meta)
	}

	builder := NewRequestBuilder().WithMessages(merged)
	req := buildGeminiRequest(t, builder)
	callPart := req.Contents[0].Parts[0]
	if callPart.FunctionCall == nil {
		t.Fatalf("expect functionCall part, got: %+v", callPart)
	}
	if string(callPart.ThoughtSignature) != "sig-abc" {
		t.Errorf("expect thoughtSignature echoed back, got: %q", callPart.ThoughtSignature)
	}
}

// TestRequestBuilderToolCallMetaJSONRoundtrip 测试 thoughtSignature 经会话 JSON 序列化后仍可恢复
func TestRequestBuilderToolCallMetaJSONRoundtrip(t *testing.T) {
	resp := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{
							FunctionCall: &genai.FunctionCall{
								ID:   "call-0",
								Name: "mcp__example__Echo",
								Args: map[string]any{"content": "hi"},
							},
							ThoughtSignature: []byte{0x00, 0xff, 0x10}, // 含非 UTF-8 字节
						},
					},
				},
			},
		},
	}
	merged := llm.AssistantMessage(messageContentFromResponse(resp, false)...)

	// 模拟会话落盘与回放
	raw, err := json.Marshal(merged)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var restored llm.Message
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	builder := NewRequestBuilder().WithMessages(restored)
	req := buildGeminiRequest(t, builder)
	callPart := req.Contents[0].Parts[0]
	if callPart.FunctionCall == nil {
		t.Fatalf("expect functionCall part, got: %+v", callPart)
	}
	if string(callPart.ThoughtSignature) != string([]byte{0x00, 0xff, 0x10}) {
		t.Errorf("expect signature restored after JSON roundtrip, got: %v", callPart.ThoughtSignature)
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

// TestSanitizeInputSchema 测试清理 Gemini 无法解析的 JSON Schema 构造
func TestSanitizeInputSchema(t *testing.T) {
	input := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"content": map[string]any{
				"type":                 "string",
				"additionalProperties": false,
			},
			"nested": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "string"},
				"properties": map[string]any{
					"inner": map[string]any{"type": "integer"},
				},
			},
		},
		"required": []any{"content"},
	}

	out := sanitizeInputSchema(input)

	// 入参不应被修改
	if _, ok := input["additionalProperties"]; !ok {
		t.Errorf("input schema must not be mutated")
	}

	// 布尔 false 的 additionalProperties 被移除
	if _, ok := out["additionalProperties"]; ok {
		t.Errorf("expect additionalProperties:false removed, got: %v", out["additionalProperties"])
	}
	// 对象形式的 additionalProperties 保留并递归清理
	nested, _ := out["properties"].(map[string]any)["nested"].(map[string]any)
	if nested["additionalProperties"].(map[string]any)["type"] != "string" {
		t.Errorf("expect object additionalProperties kept, got: %v", nested["additionalProperties"])
	}
	// 其余字段保留
	if out["type"] != "object" {
		t.Errorf("expect type object, got: %v", out["type"])
	}
	required := out["required"].([]any)
	if len(required) != 1 || required[0] != "content" {
		t.Errorf("expect required [content], got: %v", required)
	}
	content, _ := out["properties"].(map[string]any)["content"].(map[string]any)
	if _, ok := content["additionalProperties"]; ok {
		t.Errorf("expect nested additionalProperties:false removed, got: %v", content)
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
