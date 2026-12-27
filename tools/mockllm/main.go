// mockllm 提供用于本地调试的模型 API，回显最后一条用户消息的文本。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

func main() {
	addr := flag.String("l", "localhost:8000", "Listen address")
	flag.Parse()

	log.Printf("Serving on %s ...", *addr)
	log.Fatal(http.ListenAndServe(*addr, newHandler()))
}

// request 只读取生成回显所需的字段。
type request struct {
	Model    string          `json:"model"`
	Stream   *bool           `json:"stream"`
	Messages []message       `json:"messages"`
	Input    json.RawMessage `json:"input"`
	Contents []message       `json:"contents"`
}

type message struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Parts   []part          `json:"parts"`
}

type part struct {
	Text string `json:"text"`
}

// userText 兼容字符串及多段内容，按原顺序拼接文本。
func userText(messages []message) (string, error) {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != "user" {
			continue
		}
		var text string
		if json.Unmarshal(msg.Content, &text) == nil {
			return text, nil
		}
		parts := msg.Parts
		if msg.Content != nil {
			if err := json.Unmarshal(msg.Content, &parts); err != nil {
				return "", err
			}
		}
		var joined strings.Builder
		for _, p := range parts {
			joined.WriteString(p.Text)
		}
		return joined.String(), nil
	}
	return "", nil
}

// reply 是各端点共用的模拟结果。
type reply struct {
	model  string
	text   string
	stream bool
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /openai/v1/chat/completions", serve(writeChatCompletions))
	mux.HandleFunc("POST /openai/v1/responses", serve(writeResponses))
	mux.HandleFunc("POST /anthropic/v1/messages", serve(writeAnthropic))
	mux.HandleFunc("POST /ollama/api/chat", serve(writeOllama))
	mux.HandleFunc("POST /gemini/v1beta/models/{action}", serve(writeGemini))
	return mux
}

// serve 统一解析请求，并按端点选择输入字段和流式模式。
func serve(write func(http.ResponseWriter, reply)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req request
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20))
		if err := decoder.Decode(&req); err != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid JSON request", http.StatusBadRequest)
			return
		}

		result := reply{model: req.Model, stream: req.Stream != nil && *req.Stream}
		messages := req.Messages
		switch r.Pattern {
		case "POST /openai/v1/responses":
			if json.Unmarshal(req.Input, &result.text) == nil {
				write(w, result)
				return
			}
			if err := json.Unmarshal(req.Input, &messages); err != nil {
				http.Error(w, "invalid input", http.StatusBadRequest)
				return
			}
		case "POST /ollama/api/chat":
			result.stream = req.Stream == nil || *req.Stream
		case "POST /gemini/v1beta/models/{action}":
			model, action, _ := strings.Cut(r.PathValue("action"), ":")
			if model == "" || (action != "generateContent" && action != "streamGenerateContent") {
				http.NotFound(w, r)
				return
			}
			result.model = model
			result.stream = action == "streamGenerateContent"
			messages = req.Contents
		}

		text, err := userText(messages)
		if err != nil {
			http.Error(w, "invalid message content", http.StatusBadRequest)
			return
		}
		result.text = text
		write(w, result)
	}
}

type object = map[string]any

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

// sendEvent 发送一条 SSE 事件，OpenAI Chat 和 Gemini 只使用 data 字段。
func sendEvent(w http.ResponseWriter, event string, data object) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/event-stream")
	}
	if event != "" {
		data["type"] = event
		_, _ = fmt.Fprintf(w, "event: %s\n", event)
	}
	raw, _ := json.Marshal(data)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
	_ = http.NewResponseController(w).Flush()
}

func writeChatCompletions(w http.ResponseWriter, result reply) {
	created := time.Now().Unix()
	response := func(kind string, choice object) object {
		choice["index"] = 0
		return object{"id": "chatcmpl_mock", "object": kind, "created": created, "model": result.model, "choices": []object{choice}}
	}
	message := object{"role": "assistant", "content": result.text}
	if !result.stream {
		writeJSON(w, response("chat.completion", object{"message": message, "finish_reason": "stop"}))
		return
	}
	sendEvent(w, "", response("chat.completion.chunk", object{"delta": message, "finish_reason": nil}))
	sendEvent(w, "", response("chat.completion.chunk", object{"delta": object{}, "finish_reason": "stop"}))
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

func writeResponses(w http.ResponseWriter, result reply) {
	created := time.Now().Unix()
	response := func(status string, output []object) object {
		return object{"id": "resp_mock", "object": "response", "created_at": created, "model": result.model, "status": status, "output": output}
	}
	part := object{"type": "output_text", "text": result.text, "annotations": []any{}}
	item := object{"id": "msg_mock", "type": "message", "role": "assistant", "status": "completed", "content": []object{part}}
	completed := response("completed", []object{item})
	if !result.stream {
		writeJSON(w, completed)
		return
	}

	// 增量和最终消息使用相同的 item_id，便于客户端去重。
	sequence := 0
	send := func(event string, data object) {
		data["sequence_number"] = sequence
		sequence++
		sendEvent(w, event, data)
	}
	send("response.created", object{"response": response("in_progress", []object{})})
	start := object{"id": "msg_mock", "type": "message", "role": "assistant", "status": "in_progress", "content": []object{}}
	send("response.output_item.added", object{"output_index": 0, "item": start})
	send("response.content_part.added", object{"output_index": 0, "content_index": 0, "item_id": "msg_mock", "part": object{"type": "output_text", "text": "", "annotations": []any{}}})
	send("response.output_text.delta", object{"output_index": 0, "content_index": 0, "item_id": "msg_mock", "delta": result.text})
	send("response.output_text.done", object{"output_index": 0, "content_index": 0, "item_id": "msg_mock", "text": result.text})
	send("response.content_part.done", object{"output_index": 0, "content_index": 0, "item_id": "msg_mock", "part": part})
	send("response.output_item.done", object{"output_index": 0, "item": item})
	send("response.completed", object{"response": completed})
}

func writeAnthropic(w http.ResponseWriter, result reply) {
	message := object{
		"id": "msg_mock", "type": "message", "model": result.model, "role": "assistant",
		"content": []object{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": object{"input_tokens": 0, "output_tokens": 0},
	}
	if !result.stream {
		message["content"] = []object{{"type": "text", "text": result.text}}
		message["stop_reason"] = "end_turn"
		writeJSON(w, message)
		return
	}
	sendEvent(w, "message_start", object{"message": message})
	sendEvent(w, "content_block_start", object{"index": 0, "content_block": object{"type": "text", "text": ""}})
	sendEvent(w, "content_block_delta", object{"index": 0, "delta": object{"type": "text_delta", "text": result.text}})
	sendEvent(w, "content_block_stop", object{"index": 0})
	sendEvent(w, "message_delta", object{"delta": object{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": object{"output_tokens": 0}})
	sendEvent(w, "message_stop", object{})
}

func writeGemini(w http.ResponseWriter, result reply) {
	candidate := object{
		"index": 0, "finishReason": "STOP",
		"content": object{"role": "model", "parts": []object{{"text": result.text}}},
	}
	data := object{"modelVersion": result.model, "candidates": []object{candidate}}
	if result.stream {
		sendEvent(w, "", data)
		return
	}
	writeJSON(w, data)
}

func writeOllama(w http.ResponseWriter, result reply) {
	data := object{
		"model": result.model, "created_at": time.Now().UTC().Format(time.RFC3339Nano),
		"message": object{"role": "assistant", "content": result.text}, "done": false,
	}
	if result.stream {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_ = json.NewEncoder(w).Encode(data)
		_ = http.NewResponseController(w).Flush()
		data["message"] = object{"role": "assistant", "content": ""}
	}
	data["done"] = true
	data["done_reason"] = "stop"
	if result.stream {
		_ = json.NewEncoder(w).Encode(data)
		return
	}
	writeJSON(w, data)
}
