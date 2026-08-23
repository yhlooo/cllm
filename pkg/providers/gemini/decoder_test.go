package gemini

import (
	"strings"
	"testing"
)

// TestGenerateContentChunkDecoderFunctionCallIDSynthesis 测试流式解码时跨分片合成唯一 id
func TestGenerateContentChunkDecoderFunctionCallIDSynthesis(t *testing.T) {
	input := strings.Join([]string{
		`data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"a","args":{}}}]}}]}`,
		`data: {"candidates":[{"content":{"parts":[{"functionCall":{"id":"call_abc","name":"b","args":{}}},{"functionCall":{"name":"c","args":{}}}]}}]}`,
		"",
	}, "\n")

	decoder := NewGenerateContentChunkDecoder(strings.NewReader(input))

	// 第一个分片：缺失 id，合成 call-0
	chunk1, err := decoder.Next()
	if err != nil {
		t.Fatalf("Next error: %v", err)
	}
	parts := chunk1.MessageContent()
	if len(parts) != 1 || parts[0].ToolCall.ID != "call-0" {
		t.Fatalf("expect synthesized id call-0, got: %+v", parts)
	}

	// 第二个分片：已有 id 保留，缺失 id 继续按序合成
	chunk2, err := decoder.Next()
	if err != nil {
		t.Fatalf("Next error: %v", err)
	}
	parts = chunk2.MessageContent()
	if len(parts) != 2 {
		t.Fatalf("expect 2 parts, got: %d", len(parts))
	}
	if parts[0].ToolCall.ID != "call_abc" {
		t.Errorf("expect original id kept, got: %q", parts[0].ToolCall.ID)
	}
	if parts[1].ToolCall.ID != "call-1" {
		t.Errorf("expect synthesized id call-1, got: %q", parts[1].ToolCall.ID)
	}
}

// TestGenerateContentResponseDecoderFunctionCallIDSynthesis 测试非流式解码时的 id 合成
func TestGenerateContentResponseDecoderFunctionCallIDSynthesis(t *testing.T) {
	decoder := &GenerateContentResponseDecoder{
		Reader: strings.NewReader(
			`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"a","args":{}}}]}}]}`,
		),
	}

	msg, err := decoder.Next()
	if err != nil {
		t.Fatalf("Next error: %v", err)
	}
	parts := msg.MessageContent()
	if len(parts) != 1 || parts[0].ToolCall.ID != "call-0" {
		t.Fatalf("expect synthesized id call-0, got: %+v", parts)
	}
}
