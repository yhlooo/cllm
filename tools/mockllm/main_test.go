package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
	"github.com/yhlooo/cllm/pkg/providers/anthropic"
	"github.com/yhlooo/cllm/pkg/providers/gemini"
	"github.com/yhlooo/cllm/pkg/providers/ollama"
	"github.com/yhlooo/cllm/pkg/providers/openai/chatcompletions"
	"github.com/yhlooo/cllm/pkg/providers/openai/responses"
)

// TestProviderRoundTrip 验证各 provider 构造的请求能得到可解码的响应，且流式增量不会重复写入会话。
func TestProviderRoundTrip(t *testing.T) {
	handler := newHandler()
	for _, tc := range []struct {
		path     string
		provider providers.Provider
	}{
		{"/openai/v1", &chatcompletions.Provider{}},
		{"/openai/v1", &responses.Provider{}},
		{"/anthropic", &anthropic.Provider{}},
		{"/gemini/v1beta", &gemini.Provider{}},
		{"/ollama", &ollama.Provider{}},
	} {
		t.Run(tc.provider.Name(), func(t *testing.T) {
			for _, stream := range []bool{false, true} {
				req, err := tc.provider.NewRequestBuilder().
					WithContext(context.Background()).
					WithBaseURL("http://localhost:8000"+tc.path).
					WithModel("mock").
					WithStream(stream).
					WithMessages(
						llm.Message{Role: llm.RoleUser, Content: []llm.MessageContentPart{llm.TextPart("first")}},
						llm.Message{Role: llm.RoleAssistant, Content: []llm.MessageContentPart{llm.TextPart("first")}},
						llm.Message{Role: llm.RoleUser, Content: []llm.MessageContentPart{llm.TextPart("你好\n"), llm.TextPart("world")}},
					).Build()
				if err != nil {
					t.Fatal(err)
				}
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, req)
				if recorder.Code != http.StatusOK {
					t.Fatalf("stream=%v: HTTP %d: %s", stream, recorder.Code, recorder.Body)
				}
				decoder := tc.provider.NewDecoder(recorder.Body, stream)
				var got strings.Builder
				for {
					msg, err := decoder.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					for _, part := range msg.MessageContent() {
						if part.IsText() {
							got.WriteString(part.Text.Content)
						}
					}
				}
				if got.String() != "你好\nworld" {
					t.Fatalf("stream=%v: unexpected text %q", stream, got.String())
				}
			}
		})
	}
}
