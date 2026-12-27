package commands

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProviderCommands 通过根命令验证各子命令及别名对应的接口路径
func TestProviderCommands(t *testing.T) {
	for _, tc := range []struct {
		provider string
		command  string
		path     string
		response string
	}{
		{
			provider: "anthropic",
			command:  "messages",
			path:     "/v1/messages",
			response: `{"content":[{"type":"text","text":"hello"}]}`,
		},
		{
			provider: "ollama",
			command:  "chat",
			path:     "/api/chat",
			response: `{"message":{"role":"assistant","content":"hello"},"done":true}`,
		},
		{
			provider: "gemini",
			command:  "generate",
			path:     "/models/test:generateContent",
			response: `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`,
		},
		{
			provider: "gemini",
			command:  "generate-content",
			path:     "/models/test:generateContent",
			response: `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`,
		},
	} {
		t.Run(tc.provider+"/"+tc.command, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != tc.path {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				io.WriteString(w, tc.response)
			}))
			defer server.Close()

			var out strings.Builder
			cmd := NewCommand("cllm")
			cmd.SetOut(&out)
			cmd.SetArgs([]string{
				tc.provider, tc.command,
				"--base-url", server.URL,
				"--model", "test",
				"prompt",
			})

			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(out.String()) != "hello" {
				t.Fatalf("unexpected output: %q", out.String())
			}
		})
	}
}
