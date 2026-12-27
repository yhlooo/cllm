package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// runOpenAI 通过根命令执行 OpenAI 子命令并捕获标准输出
func runOpenAI(args ...string) (string, error) {
	cmd := NewCommand("cllm")
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"openai"}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestOpenAICommandHelp(t *testing.T) {
	help, err := runOpenAI()
	if err != nil || !strings.Contains(help, "chats") || !strings.Contains(help, "responses") {
		t.Fatalf("openai help: %q, %v", help, err)
	}

}

func TestOpenAIResponsesFlags(t *testing.T) {
	if _, err := runOpenAI("responses", "--stop", "end", "hello"); err == nil {
		t.Fatal("responses accepted a Chat Completions flag")
	}
}

func TestOpenAIEndpoints(t *testing.T) {
	type request struct {
		path string
		body string
	}

	// 记录每次请求，比较别名生成的请求体，并检查 dry-run 是否发起了网络调用。
	var requests []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost ||
			r.Header.Get("Authorization") != "Bearer test" ||
			r.Header.Get("X-Test") != "value" {
			t.Errorf("unexpected method or headers: %s %v", r.Method, r.Header)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		requests = append(requests, request{r.URL.Path, string(body)})
		if r.URL.Path == "/v1/chat/completions" {
			io.WriteString(w,
				`{"choices":[{"message":{"role":"assistant","content":"chat"}}]}`,
			)
			return
		}

		io.WriteString(w,
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"response"}]}]}`,
		)
	}))
	defer server.Close()

	for _, name := range []string{"chats", "chat", "chat-completions"} {
		out, err := runOpenAI(
			name,
			"-b", server.URL+"/v1/",
			"-k", "test",
			"-H", "X-Test: value",
			"-m", "model",
			"--stop", "end",
			"hello",
		)
		if err != nil || out != "chat\n" {
			t.Fatalf("%s: %q, %v", name, out, err)
		}
	}

	if len(requests) != 3 ||
		requests[0].path != "/v1/chat/completions" ||
		requests[0] != requests[1] ||
		requests[0] != requests[2] {
		t.Fatalf("unexpected Chat Completions requests: %v", requests)
	}

	for _, endpoint := range []string{"/v1/responses", "/custom"} {
		args := []string{
			"responses",
			"-b", server.URL + "/v1/",
			"-k", "test",
			"-H", "X-Test: value",
			"-m", "model",
			"--system-prompt", "system",
			"--max-output-tokens", "50",
			"--reasoning-effort", "high",
			"--temperature", "0",
			"--store",
			"hello",
		}

		// 同时指定 --url 和 --base-url 时，使用完整地址。
		if endpoint == "/custom" {
			args = append(args, "--url", server.URL+endpoint)
		}

		out, err := runOpenAI(args...)
		if err != nil || out != "response\n" {
			t.Fatalf("responses: %q, %v", out, err)
		}

		got := requests[len(requests)-1]
		var body struct {
			Instructions    string
			Temperature     *float64
			Store           bool
			Model           string
			MaxOutputTokens int `json:"max_output_tokens"`
			Input           []struct {
				Role    string
				Content []struct{ Type, Text string }
			}
			Reasoning struct{ Effort string }
		}

		if err := json.Unmarshal([]byte(got.body), &body); err != nil {
			t.Fatal(err)
		}

		if got.path != endpoint ||
			body.Model != "model" ||
			body.Instructions != "system" ||
			body.MaxOutputTokens != 50 ||
			body.Reasoning.Effort != "high" ||
			body.Temperature == nil || *body.Temperature != 0 || !body.Store ||
			len(body.Input) != 1 ||
			body.Input[0].Role != "user" ||
			len(body.Input[0].Content) != 1 ||
			body.Input[0].Content[0].Type != "input_text" ||
			body.Input[0].Content[0].Text != "hello" {
			t.Fatalf("unexpected Responses request: %v", got)
		}

		// dry-run 只改变 JSON 缩进，内容应与实际发送的请求体一致。
		dry, err := runOpenAI(append(args, "--dry-run")...)
		var compact bytes.Buffer
		if err != nil || json.Compact(&compact, []byte(dry)) != nil || compact.String() != got.body {
			t.Fatalf("unexpected dry run: %q, %v", dry, err)
		}
	}

	if len(requests) != 5 {
		t.Fatalf("dry run sent a request: %v", requests)
	}
}

// TestOpenAIResponsesStream 完成事件中的完整正文不能重复输出
func TestOpenAIResponsesStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `event: response.output_text.delta
data: {"type":"response.output_text.delta","item_id":"m","delta":"hello"}

data: {"type":"response.output_text.delta","item_id":"m","delta":" world"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"id":"m","type":"message","content":[{"type":"output_text","text":"hello world"}]}]}}

`)
	}))
	defer server.Close()
	out, err := runOpenAI("responses", "--url", server.URL, "-s", "-m", "model", "hello")
	if err != nil || out != "hello world\n" {
		t.Fatalf("stream: %q, %v", out, err)
	}
}

func TestOpenAIResponsesMCP(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "echo", Version: "1"}, nil)
	type echo struct {
		Text string `json:"text"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "echo"}, func(
		_ context.Context,
		_ *mcp.CallToolRequest,
		in echo,
	) (*mcp.CallToolResult, echo, error) {
		return nil, in, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
	tools := httptest.NewServer(handler)
	defer tools.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools []struct{ Name string }
			Input []struct {
				Type   string
				CallID string `json:"call_id"`
				Output string
			}
		}

		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}

		if len(body.Tools) != 1 || body.Tools[0].Name != "mcp__test__echo" {
			t.Errorf("unexpected tools: %+v", body.Tools)
		}

		// 第一轮请求工具调用，第二轮检查工具结果及其关联的 call_id。
		if len(body.Input) == 1 {
			io.WriteString(w,
				`{"status":"completed","output":[{"type":"function_call","name":"mcp__test__echo","call_id":"call_1","arguments":"{\"text\":\"hello\"}"}]}`,
			)
			return
		}

		if len(body.Input) != 3 ||
			body.Input[1].Type != "function_call" ||
			body.Input[2].Type != "function_call_output" ||
			body.Input[2].CallID != "call_1" || body.Input[2].Output != `{"text":"hello"}` {
			t.Errorf("unexpected tool result: %+v", body.Input)
		}

		io.WriteString(w,
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"done"}]}]}`,
		)
	}))
	defer api.Close()
	out, err := runOpenAI(
		"responses",
		"--url", api.URL,
		"--mcp", "test:"+tools.URL,
		"-m", "model",
		"hello",
	)
	if err != nil || strings.TrimSpace(out) != "done" {
		t.Fatalf("MCP: %q, %v", out, err)
	}
}
