package systemone

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"text/tabwriter"

	"github.com/yhlooo/cllm/pkg/i18n"
	"github.com/yhlooo/cllm/pkg/providers"
)

// Format 展示题目摘要或输出保留扩展字段的完整响应。
func Format(w io.Writer, format providers.OutputFormat, resp *Response, order []string) error {
	switch format {
	case providers.FormatRaw:
		_, err := w.Write(resp.Raw)
		return err

	case providers.FormatJSON:
		// 直接缩进原始响应，保留未知字段
		var buf bytes.Buffer
		if err := json.Indent(&buf, bytes.TrimSpace(resp.Raw), "", "  "); err != nil {
			return err
		}
		buf.WriteByte('\n')
		_, err := buf.WriteTo(w)
		return err

	case providers.FormatHumanReadable:
		// 优先使用提问顺序，未提供顺序时按题名排序
		if len(order) == 0 {
			order = slices.Sorted(maps.Keys(resp.Answers))
		}

		rows := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, name := range order {
			answer, ok := resp.Answers[name]
			if !ok {
				return fmt.Errorf(i18n.T(msgMissingAnswer), name)
			}

			if _, err := fmt.Fprintf(rows, "%s\t%s\n", name, answer.summary()); err != nil {
				return err
			}
		}
		return rows.Flush()

	default:
		return fmt.Errorf(i18n.T(msgFormat), format)
	}
}

// summary 直接显示肯定概率。
func (a NoulAnswer) summary() string {
	return strconv.FormatFloat(a.Noul, 'f', -1, 64)
}

// summary 显示选项名和置信度。
func (a ChoiceAnswer) summary() string {
	return fmt.Sprintf("%s\tconfidence=%.2f", a.Choice, a.Confidence)
}

// summary 保留期望分的小数部分。
func (a ScoreAnswer) summary() string {
	return fmt.Sprintf("%g\tconfidence=%.2f", a.Score, a.Confidence)
}

// summary 按图片四条边的相对位置展示定位结果。
func (a BoxAnswer) summary() string {
	confidence := "null"
	if a.Confidence != nil {
		confidence = fmt.Sprintf("%.2f", *a.Confidence)
	}

	return fmt.Sprintf("top=%g bottom=%g left=%g right=%g\tconfidence=%s",
		a.Box.Top, a.Box.Bottom, a.Box.Left, a.Box.Right, confidence)
}

// Preview 输出请求 JSON 的副本，省略内嵌图片数据。
func (p PreparedRequest) Preview(w io.Writer) error {
	var in Request
	if err := json.Unmarshal(p.JSON, &in); err != nil {
		return err
	}

	// 仅修改预演副本，原始请求中的图片保持完整
	for name, asset := range in.Assets {
		if asset.DataBase64 != "" {
			asset.DataBase64 = fmt.Sprintf(i18n.T(msgImageLength), len(asset.DataBase64))
			in.Assets[name] = asset
		}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(in)
}
