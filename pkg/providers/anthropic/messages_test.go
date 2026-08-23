package anthropic

import (
	"encoding/json"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/yhlooo/cllm/pkg/llm"
)

// TestMessageContentFromBlocksToolUse 测试非流式响应中的 tool_use 块解析
func TestMessageContentFromBlocksToolUse(t *testing.T) {
	blocks := []anthropic.ContentBlockUnion{
		{Type: "text", Text: "Let me call the tool."},
		{Type: "tool_use", ID: "toolu_1", Name: "mcp__example__Echo", Input: json.RawMessage(`{"content":"hi"}`)},
	}

	parts := messageContentFromBlocks(blocks)
	if len(parts) != 2 {
		t.Fatalf("expect 2 parts, got: %d", len(parts))
	}
	if !parts[0].IsText() || parts[0].Text.Content != "Let me call the tool." {
		t.Errorf("unexpected first part: %+v", parts[0])
	}
	if !parts[1].IsToolCall() {
		t.Fatalf("expect tool call part, got: %+v", parts[1])
	}
	call := parts[1].ToolCall
	if call.ID != "toolu_1" || call.Name != "mcp__example__Echo" {
		t.Errorf("unexpected tool call: %+v", call)
	}
	if call.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected arguments: %q", call.Arguments)
	}
}

// TestMessageStreamEventToolUse 测试流式工具调用事件解析
func TestMessageStreamEventToolUse(t *testing.T) {
	// content_block_start 事件
	start := &MessageStreamEvent{
		Event: anthropic.MessageStreamEventUnion{
			Type: "content_block_start",
			ContentBlock: anthropic.ContentBlockStartEventContentBlockUnion{
				Type:  "tool_use",
				ID:    "toolu_1",
				Name:  "mcp__example__Echo",
				Input: map[string]any{},
			},
		},
	}
	parts := start.MessageContent()
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	if parts[0].ToolCall.ID != "toolu_1" || parts[0].ToolCall.Name != "mcp__example__Echo" {
		t.Errorf("unexpected tool call: %+v", parts[0].ToolCall)
	}
	if parts[0].ToolCall.Arguments != "" {
		t.Errorf("expect empty arguments (waiting for deltas), got: %q", parts[0].ToolCall.Arguments)
	}

	// input_json_delta 事件
	delta := &MessageStreamEvent{
		Event: anthropic.MessageStreamEventUnion{
			Type:  "content_block_delta",
			Delta: anthropic.MessageStreamEventUnionDelta{Type: "input_json_delta", PartialJSON: `{"content":"hi"}`},
		},
	}
	parts = delta.MessageContent()
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	if parts[0].ToolCall.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected arguments: %q", parts[0].ToolCall.Arguments)
	}

	// 合并后应得到完整的工具调用
	merged := llm.AssistantMessage(
		llm.ToolCallPart("toolu_1", "mcp__example__Echo", ""),
		llm.ToolCallPart("", "", `{"content":"hi"}`),
	)
	var call *llm.MessageContentToolCallPart
	for _, part := range merged.Content {
		if part.IsToolCall() {
			call = part.ToolCall
		}
	}
	if call == nil {
		t.Fatalf("expect merged tool call, got: %+v", merged.Content)
	}
	if call.ID != "toolu_1" || call.Name != "mcp__example__Echo" {
		t.Errorf("unexpected merged tool call: %+v", call)
	}
	if call.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected merged arguments: %q", call.Arguments)
	}
}

// TestMessageStreamEventToolUseCompleteInput 测试 start 事件携带完整参数的情况
func TestMessageStreamEventToolUseCompleteInput(t *testing.T) {
	start := &MessageStreamEvent{
		Event: anthropic.MessageStreamEventUnion{
			Type: "content_block_start",
			ContentBlock: anthropic.ContentBlockStartEventContentBlockUnion{
				Type:  "tool_use",
				ID:    "toolu_1",
				Name:  "mcp__example__Echo",
				Input: map[string]any{"content": "hi"},
			},
		},
	}
	parts := start.MessageContent()
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	if parts[0].ToolCall.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected arguments: %q", parts[0].ToolCall.Arguments)
	}
}
