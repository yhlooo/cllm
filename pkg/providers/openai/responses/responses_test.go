package responses

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yhlooo/cllm/pkg/llm"
	"github.com/yhlooo/cllm/pkg/providers"
)

func TestStreamToolCallsAndSessionReplay(t *testing.T) {
	// 两个工具的参数片段交错到达，完成事件只携带状态。
	const stream = `data: {"type":"response.output_item.done","item":{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"opaque"}}

data: {"type":"response.output_item.added","item":{"type":"function_call","id":"a","call_id":"call_a","name":"first","arguments":""}}

data: {"type":"response.output_item.added","item":{"type":"function_call","id":"b","call_id":"call_b","name":"second","arguments":""}}

data: {"type":"response.function_call_arguments.delta","item_id":"a","delta":"{\"a\":"}

data: {"type":"response.function_call_arguments.delta","item_id":"b","delta":"{\"b\":"}

data: {"type":"response.function_call_arguments.delta","item_id":"a","delta":"1}"}

data: {"type":"response.function_call_arguments.delta","item_id":"b","delta":"2}"}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"a","call_id":"call_a","name":"first"}}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"b","call_id":"call_b","name":"second"}}

data: {"type":"response.completed","response":{"status":"completed"}}

`
	decoder := newStreamDecoder(strings.NewReader(stream))
	var parts []llm.MessageContentPart
	for {
		msg, err := decoder.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, msg.MessageContent()...)
	}

	assistant := llm.AssistantMessage(parts...)
	history := []llm.Message{
		llm.UserMessage(llm.TextPart("hello")),
		assistant,
		llm.ToolCallResultMessage("call_a", "result a"),
		llm.ToolCallResultMessage("call_b", "result b"),
	}

	// 保存本轮消息，再从磁盘重新加载，验证推理项和调用 ID 能完整回传。
	store := &llm.FileSessionStore{
		Path: filepath.Join(t.TempDir(), "history.jsonl"),
	}

	for _, msg := range history {
		if err := store.Add(msg); err != nil {
			t.Fatal(err)
		}
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := &llm.FileSessionStore{Path: store.Path}
	loaded, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}

	defer reopened.Close()

	// 同时检查当前工具调用循环和跨进程恢复会话两种路径。
	for _, messages := range [][]llm.Message{history, loaded} {
		builder := (&Provider{}).NewRequestBuilder().
			WithBaseURL(DefaultBaseURL).
			WithModel("model").
			WithOptions(&RequestOptions{}).
			WithTools([]llm.ToolDesc{
				{Name: "first"},
				{Name: "second"},
			}).
			WithMessages(messages...)

		req, err := builder.Build()
		if err != nil {
			t.Fatal(err)
		}

		var body struct {
			Input   []map[string]any
			Tools   []map[string]any
			Include []string
		}

		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}

		if len(body.Tools) != 2 ||
			body.Tools[0]["type"] != "function" ||
			body.Tools[0]["name"] != "first" ||
			len(body.Include) != 1 || body.Include[0] != "reasoning.encrypted_content" {
			t.Fatalf("unexpected tools or include: %+v", body)
		}

		items := body.Input
		if len(items) != 6 || items[1]["id"] != "rs_1" || items[1]["encrypted_content"] != "opaque" {
			t.Fatalf("unexpected reasoning item: %+v", items)
		}

		if items[2]["call_id"] != "call_a" || items[2]["arguments"] != `{"a":1}` ||
			items[3]["call_id"] != "call_b" || items[3]["arguments"] != `{"b":2}` {
			t.Fatalf("unexpected tool calls: %+v", items)
		}

		if items[4]["type"] != "function_call_output" ||
			items[4]["call_id"] != "call_a" ||
			items[4]["output"] != "result a" ||
			items[5]["call_id"] != "call_b" ||
			items[5]["output"] != "result b" {
			t.Fatalf("unexpected tool results: %+v", items)
		}
	}
}

func TestResponseFormats(t *testing.T) {
	const raw = `{
		"status": "completed",
		"output": [
			{
				"type": "reasoning",
				"id": "rs",
				"summary": [{"type": "summary_text", "text": "summary"}]
			},
			{
				"type": "message",
				"content": [
					{"type": "output_text", "text": "answer"},
					{"type": "refusal", "refusal": "no"}
				]
			}
		]
	}`

	p := &Provider{}
	msg, err := p.NewDecoder(strings.NewReader(raw), false).Next()
	if err != nil {
		t.Fatal(err)
	}

	// 隐藏推理摘要只影响人类可读输出，原始 JSON 仍应保留完整数据。
	for _, format := range []providers.OutputFormat{
		providers.FormatRaw,
		providers.FormatJSON,
		providers.FormatHumanReadable,
	} {
		var out strings.Builder
		f, err := p.NewFormatter(&out, format, false)
		if err != nil {
			t.Fatal(err)
		}

		if err := f.Format(msg); err != nil {
			t.Fatal(err)
		}

		switch format {
		case providers.FormatRaw:
			if out.String() != raw {
				t.Fatal(out.String())
			}
		case providers.FormatJSON:
			if !json.Valid([]byte(out.String())) || !strings.Contains(out.String(), "summary") {
				t.Fatal(out.String())
			}
		case providers.FormatHumanReadable:
			if strings.Contains(out.String(), "summary") || !strings.Contains(out.String(), "answer") || !strings.Contains(out.String(), "no") {
				t.Fatal(out.String())
			}
		}
	}
}

func TestResponsesErrors(t *testing.T) {
	for _, input := range []string{
		`{"status":"failed","error":{"message":"bad request"}}`,
		`{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}`,
		"data: {\"type\":\"error\",\"message\":\"bad request\"}\n\n",
		"data: {\"type\":\"response.failed\"}\n\n",
		"data: {\"type\":\"response.incomplete\"}\n\n",
		"data: invalid\n\n",
		"",
	} {
		d := (&Provider{}).NewDecoder(strings.NewReader(input), !strings.HasPrefix(input, "{"))
		if _, err := d.Next(); err == nil || err == io.EOF {
			t.Errorf("expected error for %q, got %v", input, err)
		}
	}
}

func TestResponsesAttachments(t *testing.T) {
	builder := (&Provider{}).NewRequestBuilder().
		WithBaseURL(DefaultBaseURL).
		WithModel("model").
		WithMessages(llm.UserMessage(
			llm.MessageContentPart{
				Blob: &llm.MessageContentBlobPart{
					MediaType: "image/png",
					Content:   []byte("img"),
				},
			},
			llm.MessageContentPart{
				Blob: &llm.MessageContentBlobPart{
					MediaType: "application/pdf",
					Filename:  "file.pdf",
					Content:   []byte("pdf"),
				},
			},
			llm.TextPart("describe"),
		))

	req, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}

	if req.URL.String() != "https://api.openai.com/v1/responses" {
		t.Fatal(req.URL)
	}

	var body struct {
		Input []struct {
			Content []map[string]string
		}
	}

	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if len(body.Input) != 1 || len(body.Input[0].Content) != 3 {
		t.Fatalf("unexpected input: %+v", body.Input)
	}

	parts := body.Input[0].Content
	if parts[0]["type"] != "input_image" || parts[0]["image_url"] != "data:image/png;base64,aW1n" ||
		parts[1]["type"] != "input_file" ||
		parts[1]["filename"] != "file.pdf" ||
		parts[1]["file_data"] != "data:application/pdf;base64,cGRm" ||
		parts[2]["text"] != "describe" {
		t.Fatalf("unexpected content: %+v", parts)
	}
}
