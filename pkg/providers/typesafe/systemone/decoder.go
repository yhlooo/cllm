package systemone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yhlooo/cllm/pkg/i18n"
)

// DecodeResponse 完整核对题名和题型后才交给格式化器。
func DecodeResponse(r io.Reader, questions map[string]Question) (*Response, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	// 先解析外层字段，答案根据题型分别解码
	var body struct {
		Model   string                 `json:"model"`
		Answers Named[json.RawMessage] `json:"answers"`
		Usage   json.RawMessage        `json:"usage"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if body.Model == "" || body.Answers == nil {
		return nil, errors.New(i18n.T(msgResponse))
	}

	// 用量属于整组问题
	resp := &Response{
		Model:   body.Model,
		Answers: make(map[string]Answer, len(body.Answers)),
		Raw:     raw,
	}
	if err := decodeFields(body.Usage, &resp.Usage, "input_tokens", "output_tokens"); err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}

	// 按题名关联，服务端可以按任意顺序返回答案
	for name, answer := range body.Answers {
		q, ok := questions[name]
		if !ok {
			return nil, fmt.Errorf(i18n.T(msgUnexpectedAnswer), name)
		}

		decoded, err := decodeAnswer(answer, q.Type)
		if err != nil {
			return nil, fmt.Errorf("answers.%s: %w", name, err)
		}
		resp.Answers[name] = decoded
	}

	// 在输出前检查是否漏答
	for name := range questions {
		if _, ok := resp.Answers[name]; !ok {
			return nil, fmt.Errorf(i18n.T(msgMissingAnswer), name)
		}
	}
	return resp, nil
}

// decodeFields 区分缺失的必填字段和合法的数值零。
func decodeFields(raw json.RawMessage, dest any, keys ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}

	for _, key := range keys {
		if len(fields[key]) == 0 || string(fields[key]) == "null" {
			return fmt.Errorf(i18n.T(msgRequired), key)
		}
	}

	return json.Unmarshal(raw, dest)
}

// decodeAnswer 按响应声明的类型解析答案。
func decodeAnswer(raw json.RawMessage, expected string) (Answer, error) {
	var meta struct {
		Type       string          `json:"type"`
		Box        json.RawMessage `json:"box"`
		Confidence json.RawMessage `json:"confidence"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	if meta.Type != expected {
		return nil, fmt.Errorf(i18n.T(msgAnswerType), expected, meta.Type)
	}

	// 各题型分别检查必填字段
	switch meta.Type {
	case "noul":
		var a NoulAnswer
		err := decodeFields(raw, &a, "noul")
		return a, err

	case "choice":
		var a ChoiceAnswer
		err := decodeFields(raw, &a, "choice", "confidence", "probabilities")
		return a, err

	case "score":
		var a ScoreAnswer
		err := decodeFields(raw, &a, "score", "confidence", "legend", "probabilities")
		return a, err

	case "box":
		// 定位题必须包含 confidence 字段，值可以为 null
		var a BoxAnswer
		if len(meta.Confidence) == 0 {
			return nil, fmt.Errorf(i18n.T(msgRequired), "confidence")
		}
		if err := json.Unmarshal(meta.Confidence, &a.Confidence); err != nil {
			return nil, err
		}

		err := decodeFields(meta.Box, &a.Box, "top", "bottom", "left", "right")
		return a, err

	default:
		return nil, errors.New(i18n.T(msgQuestionType))
	}
}

// DecodeError 提取 TypeSafe 错误说明，限制非标准错误页的输出长度。
func DecodeError(status int, r io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(r, 64<<10))
	if err != nil {
		return fmt.Errorf("HTTP %d: %w", status, err)
	}

	// 400 和 422 使用不同的 detail 结构
	var body struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(raw, &body) == nil && len(body.Detail) > 0 {
		switch status {
		case http.StatusBadRequest:
			// 字符串直接展示，对象保留原始 JSON
			var detail string
			if json.Unmarshal(body.Detail, &detail) != nil {
				detail = string(body.Detail)
			}
			return fmt.Errorf("HTTP %d: %s", status, detail)

		case http.StatusUnprocessableEntity:
			// 将字段名和数组下标拼成完整路径
			var issues []struct {
				Loc []any  `json:"loc"`
				Msg string `json:"msg"`
			}

			if json.Unmarshal(body.Detail, &issues) == nil && len(issues) > 0 {
				lines := make([]string, 0, len(issues))
				for _, issue := range issues {
					var path []string
					for _, item := range issue.Loc {
						path = append(path, fmt.Sprint(item))
					}
					lines = append(lines, strings.Join(path, ".")+": "+issue.Msg)
				}
				return fmt.Errorf("HTTP %d: %s", status, strings.Join(lines, "\n"))
			}
		}
	}

	// 非标准响应仅展示开头的摘要
	return fmt.Errorf("HTTP %d: %.1024s", status, bytes.TrimSpace(raw))
}
