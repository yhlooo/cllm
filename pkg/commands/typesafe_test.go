package commands

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yhlooo/cllm/pkg/providers/typesafe/systemone"
)

// runSystemOne 通过根命令调用，分别捕获标准输出和调试信息。
func runSystemOne(ctx context.Context, stdin string, args ...string) (string, string, error) {
	cmd := NewCommand("cllm")
	var out, debug bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&debug)
	cmd.SetArgs(append([]string{"typesafe", "systemone"}, args...))

	err := cmd.ExecuteContext(ctx)
	return out.String(), debug.String(), err
}

// TestSystemOneGroups 验证位置参数和普通选项不会打断题目分组。
func TestSystemOneGroups(t *testing.T) {
	out, _, err := runSystemOne(t.Context(), "",
		"--dry-run",
		"--noul", "billing=Billing?", "--true", "yes", "--false", "no",
		"--choice", "tone=Tone?", "--criteria", "a=one,two=three", "text", "-m", "jev-latest", "--criteria", "b",
		"--choice", "category=Category?", "--criteria", "a=another",
		"--score", "speed=When?", "--criteria", "0=wait", "--criteria", "now",
	)
	if err != nil {
		t.Fatal(err)
	}

	// 从预演结果核对生成的请求
	var in systemone.Request
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(err)
	}
	if in.Model != "jev-latest" || string(in.State) != `"text"` || len(in.Questions) != 4 {
		t.Fatal(out)
	}

	for name, want := range map[string]string{
		"billing":  `{"false":"no","true":"yes"}`,
		"tone":     `{"a":"one,two=three","b":null}`,
		"category": `{"a":"another"}`,
		"speed":    `["0=wait","now"]`,
	} {
		var compact bytes.Buffer
		if err := json.Compact(&compact, in.Questions[name].Criteria); err != nil || compact.String() != want {
			t.Fatalf("%s: %s (%v)", name, out, err)
		}
	}
}

// TestSystemOneState 验证位置参数和标准输入使用相同的 JSON 识别规则。
func TestSystemOneState(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  [1]\n", "[1]"},
		{`{"id":9007199254740993}`, `{"id":9007199254740993}`},
		{`"quoted"`, `"quoted"`},
		{" raw\n", `" raw\n"`},
		{`[invalid]`, `"[invalid]"`},
		{"true", `"true"`},
		{"42", `"42"`},
		{"null", `"null"`},
	} {
		for _, fromStdin := range []bool{false, true} {
			args := []string{"--dry-run", "-m", "model", "--noul", "q=x"}
			var stdin string
			if fromStdin {
				stdin = tc.input
			} else {
				args = append(args, tc.input)
			}

			out, _, err := runSystemOne(t.Context(), stdin, args...)
			if err != nil {
				t.Fatal(err)
			}

			// 去除预演的缩进，保留 JSON 类型和数字精度
			var in systemone.Request
			if err := json.Unmarshal([]byte(out), &in); err != nil {
				t.Fatal(err)
			}
			var state bytes.Buffer
			if err := json.Compact(&state, in.State); err != nil || state.String() != tc.want {
				t.Fatalf("input %q (stdin=%v): %s %v", tc.input, fromStdin, out, err)
			}
		}
	}
}

// TestSystemOneStructuredQuestions 混用长短选项、结构化内容和普通文本。
func TestSystemOneStructuredQuestions(t *testing.T) {
	out, _, err := runSystemOne(t.Context(), "",
		"--dry-run", "-m", "model", "state",
		"--noul", `billing={"title":"涉及账单问题吗"}`,
		"--true", `[{"key":"value"}]`, "--false", "other",
		"--choice", `tone=["a=b","c"]`,
		"-c", `calm={"key":"a=b"}`, "--criteria", "angry", "-c", `other=["a","b"]`,
		"--score", "urgency=How urgent?",
		"-c", `{"key": "value"}`, "--criteria", "[1,2]", "-c", "{invalid}", "-c", "0",
	)
	if err != nil {
		t.Fatal(err)
	}

	// 从预演结果核对生成的请求
	var in systemone.Request
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"billing": `{"type":"noul","instructions":{"title":"涉及账单问题吗"},"criteria":{"false":"other","true":[{"key":"value"}]}}`,
		"tone":    `{"type":"choice","instructions":["a=b","c"],"criteria":{"angry":null,"calm":{"key":"a=b"},"other":["a","b"]}}`,
		"urgency": `{"type":"score","instructions":"How urgent?","criteria":[{"key":"value"},[1,2],"{invalid}","0"]}`,
	} {
		got, err := json.Marshal(in.Questions[name])
		if err != nil || string(got) != want {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
}

// TestSystemOneRemovedFlags 确认旧文件选项由 Cobra 直接拒绝。
func TestSystemOneRemovedFlags(t *testing.T) {
	for _, flag := range []string{"--state-json", "--request", "--questions"} {
		_, _, err := runSystemOne(t.Context(), "", "--dry-run", "-m", "model", flag, "-")
		if err == nil || !strings.Contains(err.Error(), "unknown flag: "+flag) {
			t.Errorf("%s: %v", flag, err)
		}
	}
}

// TestSystemOneInvalidInput 在发起请求前拒绝无效的选项组合。
func TestSystemOneInvalidInput(t *testing.T) {
	for _, args := range [][]string{
		{"state", "--stream", "--noul", "q=x"},
		{"state", "--session-file", "file", "--noul", "q=x"},
		{"state", "--noul", "q=x", "--score", "q=y", "--criteria", "z"},
		{"state", "--noul", "q=x", "--true", "one", "--true", "two"},
		{"state", "--criteria", "x", "--choice", "q=y", "--criteria", "one"},
		{"state", "--choice", "q=x", "--criteria", "a", "--criteria", "a=b"},
		{"state", "--score", "q=x", "--true", "bad"},
		{"state", "--score", "q=x"},
		{"state", "--box", "q=x"},
		{"state"},
		{"-c", "x", "state"},
		{"state", "--noul", "q=x", "-u", "https://example.org/?model=other"},
	} {
		out, _, err := runSystemOne(t.Context(), "{}", append([]string{"--dry-run", "-m", "model"}, args...)...)
		if err == nil || out != "" {
			t.Errorf("%v: %s %v", args, out, err)
		}
	}
}

// 按与命令行相反的顺序返回答案，并附加未知字段。
const resultJSON = `{
	"model":"actual",
	"answers":{
		"a":{"type":"score","score":1.7,"confidence":0.55,"legend":{"0":"low"},"probabilities":{"0":1}},
		"z":{"type":"noul","noul":0}
	},
	"usage":{"input_tokens":2,"output_tokens":0},
	"extra":true
}`

// TestSystemOneHTTP 验证请求头、调试输出和三种结果格式。
func TestSystemOneHTTP(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v1/systemone" ||
			r.Header.Get("Authorization") != "Bearer secret" ||
			r.Header.Get("X-Test") != "private" ||
			r.Header.Get("TypeSafe-Danger-Zone-Long-Context") != "true" {
			t.Errorf("request %v", r)
		}
		w.Header().Set("X-Request-ID", "test-id")
		io.WriteString(w, resultJSON)
	}))
	defer server.Close()

	args := []string{
		"-b", server.URL + "/", "-k", "secret", "-H", "X-Test: private",
		"-v", "--allow-long-context", "-m", "alias", "state",
		"--noul", "z=x",
		"--score", "a=y", "--criteria", "low",
	}

	for _, format := range []string{"human-readable", "raw", "json"} {
		out, debug, err := runSystemOne(t.Context(), "", append(args, "-o", format)...)
		if err != nil {
			t.Fatal(err)
		}

		// 调试输出应包含原始请求头、正文以及响应头
		for _, want := range []string{
			"> POST /v1/systemone HTTP/1.1\n",
			"> Authorization: Bearer secret\n",
			"> X-Test: private\n",
			">\n> {\n>   \"model\": \"alias\",\n>   \"state\": \"state\",\n>   \"questions\": {",
			">       \"instructions\": \"x\"",
			"< HTTP/1.1 200 OK\n",
			"< X-Request-Id: test-id\n",
		} {
			if !strings.Contains(debug, want) {
				t.Fatalf("missing %q in verbose output: %s", want, debug)
			}
		}

		// 标准输出只包含选定格式的结果
		switch format {
		case "human-readable":
			if strings.Join(strings.Fields(out), " ") != "z 0 a 1.7 confidence=0.55" {
				t.Fatal(out)
			}
		case "raw":
			if out != resultJSON {
				t.Fatal(out)
			}
		case "json":
			if !json.Valid([]byte(out)) || !strings.Contains(out, `"extra": true`) {
				t.Fatal(out)
			}
		}
	}

	// 预演不增加请求次数，正文只出现在标准输出
	out, debug, err := runSystemOne(t.Context(), "", append(args, "--dry-run")...)
	if err != nil || !json.Valid([]byte(out)) ||
		!strings.Contains(debug, "> Authorization: Bearer secret\n") || strings.Contains(debug, "> {") {
		t.Fatalf("dry-run: %v, stdout %q, stderr %q", err, out, debug)
	}
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
}

// TestSystemOneImages 核对 multipart 顺序、图片内容及定位结果。
func TestSystemOneImages(t *testing.T) {
	const png = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="
	image, _ := base64.StdEncoding.DecodeString(png)
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, image, 0600); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom" || r.Header.Get("TypeSafe-Danger-Zone-Images") != "true" {
			t.Error(r)
		}
		reader, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}

		// 第一段声明图片占位符和对应的分段名
		first, err := reader.NextPart()
		if err != nil || first.FormName() != "request" || first.Header.Get("Content-Type") != "application/json" {
			t.Error(err)
			return
		}
		var in systemone.Request
		if err := json.NewDecoder(first).Decode(&in); err != nil {
			t.Error(err)
			return
		}

		// 第二段的内容应与原文件一致
		part, err := reader.NextPart()
		if err != nil || part.FormName() != in.Assets["photo"].Part || part.Header.Get("Content-Type") != "image/png" {
			t.Error(err)
			return
		}
		data, err := io.ReadAll(part)
		if err != nil || !bytes.Equal(data, image) {
			t.Error("bad image")
		}

		io.WriteString(w, `{
			"model":"vision",
			"answers":{"area":{"type":"box","box":{"left":0,"right":1,"top":0,"bottom":1},"confidence":null}},
			"usage":{"input_tokens":1,"output_tokens":0}
		}`)
	}))
	defer server.Close()

	out, debug, err := runSystemOne(t.Context(), "",
		"-v", "-u", server.URL+"/custom?model=vision",
		"--allow-images", "-a", "photo="+path,
		"photo", "--box", "area=locate",
	)
	if err != nil || !strings.Contains(out, "top=0 bottom=1 left=0 right=1") || !strings.Contains(out, "confidence=null") {
		t.Fatal(out, err)
	}

	// 打印调试信息不能消耗待发送的请求体
	if !strings.Contains(debug, "> POST /custom?model=vision HTTP/1.1") ||
		!strings.Contains(debug, `form-data; name="request"`) ||
		!strings.Contains(debug, string(image)) {
		t.Fatalf("incomplete multipart trace: %q", debug)
	}
}

// TestSystemOneErrors 验证服务端和解码错误均只触发一次请求。
func TestSystemOneErrors(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{400, `{"detail":{"message":"problem"}}`, "problem"},
		{422, `{"detail":[{"loc":["body","questions","q"],"msg":"missing"}]}`, "body.questions.q"},
		{429, "limited", "429"},
		{503, "busy", "503"},
		{200, resultJSON, `"a"`},
		{200, `{"model":"m","answers":{"z":{"type":"choice","choice":"x"}},"usage":{"input_tokens":1,"output_tokens":0}}`, "answers.z"},
	} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))

		out, _, err := runSystemOne(t.Context(), "", "-b", server.URL, "-m", "m", "state", "--noul", "z=test")
		server.Close()
		if calls.Load() != 1 || out != "" || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%d: %s %v", tc.status, out, err)
		}
	}
}

// TestSystemOneCancel 确认请求继承根命令的取消信号。
func TestSystemOneCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	// 服务端收到请求后取消 CLI 上下文，等待客户端断开
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("request was not canceled")
		}
	}))
	defer server.Close()

	_, _, err := runSystemOne(ctx, "", "-b", server.URL, "-m", "model", "state", "--noul", "q=test")
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
