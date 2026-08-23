package ollama

import (
	"testing"
)

// TestMessageContentToolCalls 测试响应中的工具调用解析
func TestMessageContentToolCalls(t *testing.T) {
	msg := &ChatResponseMessage{
		ChatResponse: ChatResponse{
			Message: ChatMessage{
				Role:    "assistant",
				Content: "",
				ToolCalls: []ToolCall{
					{
						ID: "toolu_1",
						Function: ToolCallFunction{
							Index:     0,
							Name:      "mcp__example__Echo",
							Arguments: map[string]any{"content": "hi"},
						},
					},
				},
			},
		},
	}

	parts := msg.MessageContent()
	if len(parts) != 1 {
		t.Fatalf("expect 1 part, got: %d", len(parts))
	}
	if !parts[0].IsToolCall() {
		t.Fatalf("expect tool call part, got: %+v", parts[0])
	}
	call := parts[0].ToolCall
	if call.ID != "toolu_1" || call.Name != "mcp__example__Echo" {
		t.Errorf("unexpected tool call: %+v", call)
	}
	if call.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected arguments: %q", call.Arguments)
	}
}

// TestMessageContentToolCallsMissingID 测试缺少 id 时以序号合成
func TestMessageContentToolCallsMissingID(t *testing.T) {
	msg := &ChatResponseMessage{
		ChatResponse: ChatResponse{
			Message: ChatMessage{
				Role: "assistant",
				ToolCalls: []ToolCall{
					{
						Function: ToolCallFunction{
							Index:     2,
							Name:      "mcp__example__Echo",
							Arguments: map[string]any{},
						},
					},
				},
			},
		},
	}

	parts := msg.MessageContent()
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	if parts[0].ToolCall.ID != "call-2" {
		t.Errorf("expect synthesized id call-2, got: %q", parts[0].ToolCall.ID)
	}
	if parts[0].ToolCall.Arguments != "{}" {
		t.Errorf("expect arguments {}, got: %q", parts[0].ToolCall.Arguments)
	}
}

// TestMessageContentWithTextAndToolCalls 测试文本与工具调用共存
func TestMessageContentWithTextAndToolCalls(t *testing.T) {
	msg := &ChatResponseMessage{
		ChatResponse: ChatResponse{
			Message: ChatMessage{
				Role:     "assistant",
				Content:  "Checking ...",
				Thinking: "thinking content",
				ToolCalls: []ToolCall{
					{
						ID: "toolu_1",
						Function: ToolCallFunction{
							Index:     0,
							Name:      "mcp__example__Echo",
							Arguments: map[string]any{"content": "hi"},
						},
					},
				},
			},
		},
	}

	parts := msg.MessageContent()
	if len(parts) != 3 {
		t.Fatalf("expect 3 parts, got: %d", len(parts))
	}
	if !parts[0].IsReasoning() || parts[0].Reasoning.Content != "thinking content" {
		t.Errorf("unexpected first part: %+v", parts[0])
	}
	if !parts[1].IsText() || parts[1].Text.Content != "Checking ..." {
		t.Errorf("unexpected second part: %+v", parts[1])
	}
	if !parts[2].IsToolCall() {
		t.Errorf("expect tool call part, got: %+v", parts[2])
	}
}
