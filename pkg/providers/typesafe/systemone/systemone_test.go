package systemone

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/yhlooo/cllm/pkg/providers"
)

// TestCriteriaLimits 检查不同题型允许的标准和档位数量。
func TestCriteriaLimits(t *testing.T) {
	options := make(map[string]any)
	for i := 0; i < 255; i++ {
		options[strconv.Itoa(i)] = nil
	}
	choices, _ := json.Marshal(options)
	options["extra"] = "extra"
	tooMany, _ := json.Marshal(options)

	for _, tc := range []struct {
		kind     string
		criteria string
		valid    bool
	}{
		{"choice", string(choices), true},
		{"choice", string(tooMany), false},
		{"choice", `{}`, false},
		{"score", `["a","b","c","d","e","f","g","h","i","j"]`, true},
		{"score", `[]`, false},
		{"noul", `{"true":{},"false":["x"]}`, true},
		{"noul", `{"invalid":null}`, false},
		{"box", `{}`, false},
	} {
		q := Question{Type: tc.kind, Criteria: json.RawMessage(tc.criteria)}
		if err := q.validateCriteria(); (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.kind, err)
		}
	}
}

// TestDecodeAndFormat 验证解码、排序和输出失败时的处理。
func TestDecodeAndFormat(t *testing.T) {
	const raw = `{
		"model":"m",
		"answers":{
			"z":{"type":"noul","noul":0},
			"a":{"type":"choice","choice":"calm","confidence":0.7,"probabilities":{"calm":0.8,"angry":0.2}}
		},
		"usage":{"input_tokens":1,"output_tokens":0}
	}`

	// 保留各选项概率和合法的零值
	questions := map[string]Question{"z": {Type: "noul"}, "a": {Type: "choice"}}
	result, err := DecodeResponse(strings.NewReader(raw), questions)
	if err != nil {
		t.Fatal(err)
	}
	if result.Answers["a"].(ChoiceAnswer).Probabilities["calm"] != 0.8 {
		t.Fatal(result.Answers)
	}

	// 未传入题目顺序时按名称排序
	var out bytes.Buffer
	if err := Format(&out, providers.FormatHumanReadable, result, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Join(strings.Fields(out.String()), " ") != "a calm confidence=0.70 z 0" {
		t.Fatal(out.String())
	}

	// 三种格式均需返回管道写入错误
	reader, writer := io.Pipe()
	_ = reader.Close()
	defer writer.Close()
	for _, format := range []providers.OutputFormat{providers.FormatHumanReadable, providers.FormatJSON, providers.FormatRaw} {
		err := Format(writer, format, result, nil)
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%s: %v", format, err)
		}
	}

	// 缺字段、缺题和多余的 JSON 都属于无效响应
	for _, invalid := range []string{
		strings.Replace(raw, `"noul":0`, `"noul":null`, 1),
		strings.Replace(raw, `,"noul":0`, "", 1),
		strings.Replace(raw, `"z":{"type":"noul","noul":0},`, "", 1),
		raw + "{}",
	} {
		if _, err := DecodeResponse(strings.NewReader(invalid), questions); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}

// TestInlineImagePreview 验证协议层预演时省略内嵌图片数据。
func TestInlineImagePreview(t *testing.T) {
	const png = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="

	req, err := BuildRequest(t.Context(), Request{
		Model:     "vision",
		State:     json.RawMessage(`"photo"`),
		Questions: Named[Question]{"q": {Type: "box"}},
		Assets:    Named[Asset]{"photo": {Type: "image", Format: "png", DataBase64: png}},
	}, RequestOptions{AllowImages: true})
	if err != nil {
		t.Fatal(err)
	}
	defer req.HTTP.Body.Close()

	var out bytes.Buffer
	if err := req.Preview(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), png) || !strings.Contains(out.String(), "data_base64") {
		t.Fatal(out.String())
	}
}
