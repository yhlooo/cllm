package gemini

import (
	"testing"

	"google.golang.org/genai"

	"github.com/yhlooo/cllm/pkg/providers"
)

// TestMessageContentFromResponseFunctionCall 测试 functionCall part 解析
func TestMessageContentFromResponseFunctionCall(t *testing.T) {
	resp := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{Text: "Let me call the tool."},
						{
							FunctionCall: &genai.FunctionCall{
								ID:   "call_abc",
								Name: "mcp__example__Echo",
								Args: map[string]any{"content": "hi"},
							},
						},
					},
				},
			},
		},
	}

	parts := messageContentFromResponse(resp, false)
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
	if call.ID != "call_abc" || call.Name != "mcp__example__Echo" {
		t.Errorf("unexpected tool call: %+v", call)
	}
	if call.Arguments != `{"content":"hi"}` {
		t.Errorf("unexpected arguments: %q", call.Arguments)
	}
}

// TestMessageContentFromResponseFunctionCallThoughtSignature 测试 functionCall 的 thoughtSignature 保留
func TestMessageContentFromResponseFunctionCallThoughtSignature(t *testing.T) {
	signature := []byte("sig-abc")
	resp := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{
							FunctionCall: &genai.FunctionCall{
								ID:   "call_abc",
								Name: "mcp__example__Echo",
								Args: map[string]any{"content": "hi"},
							},
							ThoughtSignature: signature,
						},
					},
				},
			},
		},
	}

	parts := messageContentFromResponse(resp, false)
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	// 签名以 base64 编码存入 Meta
	if got := decodeThoughtSignature(parts[0].ToolCall.Meta); string(got) != string(signature) {
		t.Errorf("expect thoughtSignature preserved, got: %q", got)
	}
}

// TestRetryableReason 测试 MALFORMED_FUNCTION_CALL 标记为可重试
func TestRetryableReason(t *testing.T) {
	malformed := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{FinishReason: genai.FinishReasonMalformedFunctionCall},
		},
	}
	if reason, ok := retryableReason(malformed); !ok || reason != string(genai.FinishReasonMalformedFunctionCall) {
		t.Errorf("expect retryable for MALFORMED_FUNCTION_CALL, got: %q, %v", reason, ok)
	}

	stop := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{FinishReason: genai.FinishReasonStop},
		},
	}
	if _, ok := retryableReason(stop); ok {
		t.Errorf("expect not retryable for STOP")
	}

	empty := genai.GenerateContentResponse{}
	if _, ok := retryableReason(empty); ok {
		t.Errorf("expect not retryable for empty response")
	}
}

// TestGenerateContentChunkRetryableReason 测试流式 chunk 的可重试标记
func TestGenerateContentChunkRetryableReason(t *testing.T) {
	chunk := &GenerateContentChunk{
		GenerateContentResponse: genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{
				{FinishReason: genai.FinishReasonMalformedFunctionCall},
			},
		},
	}
	if err := providers.RetryableErrorFrom(chunk); err == nil {
		t.Errorf("expect retryable error from malformed chunk")
	}

	normal := &GenerateContentChunk{
		GenerateContentResponse: genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{
				{FinishReason: genai.FinishReasonStop},
			},
		},
	}
	if err := providers.RetryableErrorFrom(normal); err != nil {
		t.Errorf("expect no retryable error from normal chunk, got: %v", err)
	}
}

// TestAssignFunctionCallIDs 测试缺失 id 的 functionCall 合成
func TestAssignFunctionCallIDs(t *testing.T) {
	parts := []*genai.Part{
		{FunctionCall: &genai.FunctionCall{Name: "a"}},
		{FunctionCall: &genai.FunctionCall{ID: "call_abc", Name: "b"}},
		{FunctionCall: &genai.FunctionCall{Name: "c"}},
	}

	seq := 0
	assignFunctionCallIDs(parts, &seq)

	if parts[0].FunctionCall.ID != "call-0" {
		t.Errorf("expect call-0, got: %q", parts[0].FunctionCall.ID)
	}
	if parts[1].FunctionCall.ID != "call_abc" {
		t.Errorf("expect original id kept, got: %q", parts[1].FunctionCall.ID)
	}
	if parts[2].FunctionCall.ID != "call-1" {
		t.Errorf("expect call-1, got: %q", parts[2].FunctionCall.ID)
	}
}

// TestMessageContentFromResponseFunctionCallEmptyArgs 测试空参数归一化为 "{}"
func TestMessageContentFromResponseFunctionCallEmptyArgs(t *testing.T) {
	resp := genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{
							FunctionCall: &genai.FunctionCall{
								ID:   "call_abc",
								Name: "mcp__example__Echo",
							},
						},
					},
				},
			},
		},
	}

	parts := messageContentFromResponse(resp, false)
	if len(parts) != 1 || !parts[0].IsToolCall() {
		t.Fatalf("expect 1 tool call part, got: %+v", parts)
	}
	if parts[0].ToolCall.Arguments != "{}" {
		t.Errorf("expect arguments {}, got: %q", parts[0].ToolCall.Arguments)
	}
}
