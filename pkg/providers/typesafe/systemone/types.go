// Package systemone 实现 TypeSafe System One 的请求和响应协议。
package systemone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/yhlooo/cllm/pkg/i18n"
)

// Request 对同一份内容提出的一组问题。
type Request struct {
	// 模型与所有题目共用的内容
	Model string          `json:"model,omitempty"`
	State json.RawMessage `json:"state"`

	// 分别按题名和图片占位符索引
	Questions Named[Question] `json:"questions"`
	Assets    Named[Asset]    `json:"assets,omitempty"`
}

// Question 的指令和标准可以包含结构化内容。
type Question struct {
	Type string `json:"type"` // noul、choice、score 或 box

	Instructions json.RawMessage `json:"instructions,omitempty"`
	Criteria     json.RawMessage `json:"criteria,omitempty"`
}

// Asset 使用内嵌图片或 multipart 分段。
type Asset struct {
	Type string `json:"type"`

	// 内嵌图片的格式和内容
	Format     string `json:"format,omitempty"`
	DataBase64 string `json:"data_base64,omitempty"`

	// multipart 图片分段名
	Part string `json:"part,omitempty"`
}

// Named 保存按名称索引的题目、选项、图片或答案。
type Named[T any] map[string]T

// UnmarshalJSON 逐项读取，避免相同的名称被后一个值静默覆盖。
func (m *Named[T]) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil {
		return err
	}
	if start != json.Delim('{') {
		return errors.New(i18n.T(msgObject))
	}

	// 先检查名称，再读取对应的值
	items := make(Named[T])
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		name := key.(string)
		if _, ok := items[name]; ok {
			return fmt.Errorf(i18n.T(msgDuplicate), name)
		}

		var value T
		if err := dec.Decode(&value); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		items[name] = value
	}

	// 完整读到对象结尾后才替换原值
	if _, err := dec.Token(); err != nil {
		return err
	}
	*m = items
	return nil
}

// Response 保存可读输出所需的答案及完整原始响应。
type Response struct {
	Model   string
	Answers map[string]Answer
	Usage   Usage

	Raw []byte // 保留服务端返回的所有扩展字段
}

// Usage 是整次请求的用量。
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// Answer 仅由四种题型的答案实现。
type Answer interface {
	summary() string
}

// NoulAnswer 表示肯定概率。
type NoulAnswer struct {
	Noul float64 `json:"noul"`
}

// ChoiceAnswer 包括所选选项、置信度和概率分布。
type ChoiceAnswer struct {
	Choice        string             `json:"choice"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

// ScoreAnswer 保留期望分和各档位定义。
type ScoreAnswer struct {
	Score         float64                    `json:"score"`
	Confidence    float64                    `json:"confidence"`
	Legend        map[string]json.RawMessage `json:"legend"`
	Probabilities map[string]float64         `json:"probabilities"`
}

// BoxAnswer 的坐标为相对于图片尺寸的比例。
type BoxAnswer struct {
	Box struct {
		Top    float64 `json:"top"`
		Bottom float64 `json:"bottom"`
		Left   float64 `json:"left"`
		Right  float64 `json:"right"`
	} `json:"box"`

	// 模型未提供置信度时为 nil
	Confidence *float64 `json:"confidence"`
}
